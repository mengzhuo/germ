package app

import (
	"image"
	"image/color"
	"slices"
	"strings"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/mengzhuo/germ/internal/terminal"
)

// gioRowKey identifies a cached row by govt's stable logical-line ID. Part
// disambiguates rows of one soft-wrapped line that share the ID. Content
// equality is checked separately, because Gen also advances on cursor moves.
type gioRowKey struct {
	id   uint64
	part uint32
}

type gioRowCacheEntry struct {
	key   gioRowKey
	ops   op.Ops
	call  op.CallOp
	cells []terminal.ScreenCell
	used  uint64
	valid bool
}

// gioRowPaint is everything besides the row cells that affects the recorded
// glyph/background ops. Changing any of it invalidates every cached row.
type gioRowPaint struct {
	cellW, cellH    float32
	lineW           int
	fontSize        float64
	face            gfont.Font
	selection       color.NRGBA
	selText         color.NRGBA
	hasSelText      bool
	minimumContrast float64
	background      terminal.ScreenColor
}

type gioRowStyleKey struct {
	cols, rows int
	measuredPx int
	palette    [256]terminal.ScreenColor
	paint      gioRowPaint
}

// invalidateGioRows drops every row's recorded ops. Use it for changes that
// alter all rows (font, palette/theme, colour or geometry), not for scrolling.
func (st *gioState) invalidateGioRows() {
	clear(st.rowRing)
	st.rowRing = nil
	st.rowIndex = nil
	st.rowNext = 0
	st.rowStyleValid = false
}

// gioPrepareRows selects the ring for this frame's global paint settings.
// Geometry changes invalidate it; otherwise the same ring is reused.
func (st *gioState) gioPrepareRows(style gioRowStyleKey) {
	if st.rowStyleValid && st.rowStyle == style && len(st.rowRing) > 0 {
		return
	}
	// A style change is a full redraw by contract, so old ops need not survive.
	st.rowRing = make([]*gioRowCacheEntry, max(8, 2*style.rows))
	st.rowIndex = make(map[gioRowKey]*gioRowCacheEntry, len(st.rowRing))
	st.rowNext = 0
	st.rowStyle = style
	st.rowStyleValid = true
}

// gioLookupRow returns an existing ring slot with the same identity and
// content, including rows that moved on screen (scroll) or were painted in an
// earlier frame.
func (st *gioState) gioLookupRow(key gioRowKey, row []terminal.ScreenCell) *gioRowCacheEntry {
	entry := st.rowIndex[key]
	if entry != nil && entry.valid && entry.key == key && slices.Equal(entry.cells, row) {
		return entry
	}
	return nil
}

// gioAcquireRowSlot finds a slot for a row that must be recorded. It prefers
// a stale slot with the same identity (a changed row) and otherwise advances
// the ring cursor past slots used by the current frame. A slot referenced by
// the current frame must never be reset: its CallOp is already in gtx.Ops.
func (st *gioState) gioAcquireRowSlot(key gioRowKey) *gioRowCacheEntry {
	if st.rowIndex == nil {
		st.rowIndex = make(map[gioRowKey]*gioRowCacheEntry, len(st.rowRing))
	}
	if entry := st.rowIndex[key]; entry != nil && entry.used != st.rowFrame {
		return entry
	}
	for range st.rowRing {
		idx := st.rowNext % len(st.rowRing)
		st.rowNext++
		entry := st.rowRing[idx]
		if entry == nil {
			entry = &gioRowCacheEntry{}
			st.rowRing[idx] = entry
			st.rowIndex[key] = entry
			return entry
		}
		if entry.used != st.rowFrame {
			// The slot's old key must stop resolving before the caller gives
			// the slot its new identity.
			if old, ok := st.rowIndex[entry.key]; ok && old == entry {
				delete(st.rowIndex, entry.key)
			}
			st.rowIndex[key] = entry
			return entry
		}
	}
	// The ring is at least twice the visible row count, so a slot is always
	// available. Keep a defensive fallback for rows growing behind our back.
	entry := &gioRowCacheEntry{}
	st.rowRing = append(st.rowRing, entry)
	st.rowIndex[key] = entry
	return entry
}

// gioRowKeyAt returns the stable cache key of screen row y. Missing identities
// fall back to y so distinct rows can never alias one ops buffer.
func gioRowKeyAt(snap *terminal.ScreenSnapshot, y int, prev gioRowKey, part uint32) (gioRowKey, uint32) {
	if y < len(snap.RowKeys) {
		id := snap.RowKeys[y].ID
		if id != 0 {
			if y > 0 && id == prev.id {
				part++
			} else {
				part = 0
			}
			return gioRowKey{id: id, part: part}, part
		}
	}
	return gioRowKey{id: ^uint64(0), part: uint32(y)}, part
}

// gioRecordRow builds a row's glyph, background and decoration ops once into
// its own op.Ops. The coordinates are relative to the row origin so scrolling
// can replay the same ops at a different y offset without shaping again.
func (st *gioState) gioRecordRow(gtx layout.Context, entry *gioRowCacheEntry, row []terminal.ScreenCell, p gioRowPaint) {
	entry.ops.Reset()
	rec := op.Record(&entry.ops)
	rg := gtx
	rg.Ops = &entry.ops
	for x := 0; x < len(row); {
		c := row[x]
		if c.Cont {
			x++
			continue
		}
		start := x
		end, text := gioCellRun(row, x)
		x = end
		span := end - start
		left := float32(start) * p.cellW
		right := left + float32(span)*p.cellW
		l, r := int(left+0.5), int(right+0.5)
		yy := 0
		by := int(p.cellH + 0.5)
		bgRect := image.Rect(l, yy, r+1, by+1)
		if c.BG != p.background {
			paint.FillShape(rg.Ops, gioScreenColor(c.BG), clip.Rect(bgRect).Op())
		}
		if c.Selected {
			paint.FillShape(rg.Ops, p.selection, clip.Rect(bgRect).Op())
		}
		fg := gioTerminalCellInk(c, p.selection, p.selText, p.hasSelText, p.minimumContrast)
		if !c.Invisible && gioFullBlockRun(text) {
			paint.FillShape(rg.Ops, fg, clip.Rect(bgRect).Op())
		} else if !c.Invisible && strings.TrimSpace(text) != "" {
			off := op.Offset(image.Pt(l, yy)).Push(rg.Ops)
			lbl := material.Label(st.th, unit.Sp(float32(p.fontSize)), text)
			lbl.Font = st.gioTerminalFace(p.face, c)
			lbl.Color = fg
			lbl.MaxLines = 1
			lbl.Layout(rg)
			off.Pop()
		}
		if !c.Invisible && (c.Underline || c.Strikethrough || c.Overline) {
			if c.Overline {
				lineY := yy + p.lineW + 1
				gioFillRect(rg.Ops, image.Rect(l, lineY, r, lineY+p.lineW), fg)
			}
			if c.Strikethrough {
				lineY := yy + int(p.cellH*0.55)
				gioFillRect(rg.Ops, image.Rect(l, lineY, r, lineY+p.lineW), fg)
			}
			if c.Underline {
				lineY := by - p.lineW*2
				gioFillRect(rg.Ops, image.Rect(l, lineY, r, lineY+p.lineW), fg)
			}
		}
	}
	entry.call = rec.Stop()
	entry.cells = append(entry.cells[:0], row...)
	entry.valid = true
}
