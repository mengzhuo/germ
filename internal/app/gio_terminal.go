package app

// The Gio terminal renderer. It draws ScreenSnapshot cells with their
// attributes (bold, italic, underline, strike, overline, faint), honours
// padding, draws a real cursor shape and a scrollback indicator, and takes
// its selection colour from the active theme.

import (
	"image"
	"image/color"
	"strings"

	gfont "gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	"github.com/mengzhuo/germ/internal/terminal"

	"github.com/mengzhuo/germ/internal/config"
)

func (st *gioState) measureCell(shaper *text.Shaper, face gfont.Font, px int) (float32, float32) {
	if px < 1 {
		px = 13
	}
	shaper.LayoutString(text.Parameters{Font: face, PxPerEm: fixed.I(px), MaxLines: 1}, "M")
	var advance float32
	for {
		g, ok := shaper.NextGlyph()
		if !ok {
			break
		}
		advance += float32(g.Advance) / 64
	}
	if advance <= 0 {
		advance = float32(px) * 0.6
	}
	line := float32(px) * 1.4
	if line < 1 {
		line = 1
	}
	return advance, line
}

// gioTerminalCellInk is the ink for one cell. It uses the snapshot's own
// foreground and background, never the UI palette. Faint is blended 50%
// into the cell's actual background (not the screen default), a selected cell
// takes SelectionText and a composite selection background, and the configured
// WCAG minimumContrast is applied to text but not to box graphics or emoji,
// matching the old terminal view. A zero minimum contrast leaves colours as
// the program chose them.
func gioTerminalCellInk(c terminal.ScreenCell, selection, selText color.NRGBA, hasSelText bool, minimumContrast float64) color.NRGBA {
	fg := gioScreenColor(c.FG)
	bg := gioScreenColor(c.BG)
	if c.Faint {
		fg = gioMix(fg, bg, 0.5)
	}
	if c.Selected {
		bg = gioOver(selection, bg)
		if hasSelText {
			fg = selText
		}
	}
	if minimumContrast > 1 && !gioContrastExempt(gioFirstRune(c.Text)) {
		want := terminal.MinimumContrast(screenColorFromNRGBA(fg), screenColorFromNRGBA(bg), minimumContrast)
		fg = color.NRGBA{R: want.R, G: want.G, B: want.B, A: 0xff}
	}
	return fg
}

func screenColorFromNRGBA(c color.NRGBA) terminal.ScreenColor {
	return terminal.ScreenColor{R: c.R, G: c.G, B: c.B}
}

func gioFirstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

// gioContrastExempt lists glyphs whose ink is geometry/colour, not a text
// colour: box drawing and block elements, powerline separators, and emoji.
// The old NSGo renderer drew the first two groups itself and excluded all of
// them from minimum-contrast adjustment.
func gioContrastExempt(r rune) bool {
	return r >= 0x2500 && r <= 0x259f || r >= 0xe0b0 && r <= 0xe0b7 ||
		r >= 0x1f000 && r <= 0x1faff || r >= 0x2600 && r <= 0x27bf
}

// gioOver composites an alpha colour over an opaque background. It is used
// for measuring minimum contrast against the colours actually painted.
func gioOver(fg, bg color.NRGBA) color.NRGBA {
	return gioMix(bg, fg, float64(fg.A)/255)
}

// gioCellRun returns the end and text of the same-style cell run starting at
// start. A wide cell is two columns; continuation cells are never drawn again.
func gioCellRun(row []terminal.ScreenCell, start int) (end int, text string) {
	c := row[start]
	step := 1
	if c.Wide {
		step = 2
	}
	end = start + step
	text = c.Text
	if !c.Wide {
		size := len(text)
		for end < len(row) {
			n := row[end]
			if n.Wide || n.Cont || !gioSameScreenStyle(n, c) {
				break
			}
			size += len(n.Text)
			end++
		}
		if end > start+1 {
			var b strings.Builder
			b.Grow(size)
			for i := start; i < end; i++ {
				b.WriteString(row[i].Text)
			}
			text = b.String()
		}
	}
	return end, text
}

// gioFullBlockRun reports whether text consists only of U+2588 FULL BLOCK.
// That Unicode cell is geometric, not a proportional font glyph: terminals
// paint it over the entire cell rectangle so foreground and background blocks
// have exactly the same dimensions.
func gioFullBlockRun(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r != '█' {
			return false
		}
	}
	return true
}

func gioSameScreenStyle(a, b terminal.ScreenCell) bool {
	return a.FG == b.FG && a.BG == b.BG && a.Selected == b.Selected &&
		a.Bold == b.Bold && a.Italic == b.Italic && a.Underline == b.Underline &&
		a.Strikethrough == b.Strikethrough && a.Blink == b.Blink && a.Faint == b.Faint &&
		a.Invisible == b.Invisible && a.Overline == b.Overline
}

func (st *gioState) gioTerminalFace(base gfont.Font, c terminal.ScreenCell) gfont.Font {
	if c.Bold {
		base.Weight = gfont.Bold
	}
	if c.Italic {
		base.Style = gfont.Italic
	}
	return base
}

// drawTerminal paints the active terminal in the area below top.
func (st *gioState) drawTerminal(gtx layout.Context, top int) {
	term := st.activeTerminal()
	if term == nil {
		return
	}
	if st.redrawTerm != term {
		if st.redrawTerm != nil {
			st.redrawTerm.SetRedraw(nil)
		}
		st.redrawTerm = term
		term.SetRedraw(st.wake)
	}
	cfg := st.a.config()
	// Use the configured theme or the default palette for this appearance.
	th := st.a.gioTerminalTheme(st.gioLight())
	if th != nil && (th != st.lastTheme || st.lastTerm != term) {
		// A terminal is themed per instance: switching tabs must re-apply it.
		term.ApplyTheme(th)
		st.lastTheme = th
		st.lastTerm = term
		st.invalidateGioRows()
	}
	if err := term.Snapshot(&st.snap); err != nil {
		return
	}
	t := st.gioColorsFor()
	max := gtx.Constraints.Max
	area := image.Rectangle{Min: image.Pt(0, top), Max: max}
	areaClip := clip.Rect(area).Push(gtx.Ops)
	event.Op(gtx.Ops, &st.pointerTag)
	paint.Fill(gtx.Ops, t.base)

	fontSize := cfg.Font.Size
	if fontSize <= 0 {
		fontSize = 13
	}
	px := gtx.Sp(unit.Sp(float32(fontSize)))
	family := st.fontFamily
	if family == "" {
		family = "Go Mono"
	}
	face := gfont.Font{Typeface: gfont.Typeface(family)}
	if cfg.Font.Italic {
		face.Style = gfont.Italic
	}
	spacingX := int(gtx.Dp(unit.Dp(float32(cfg.Font.LetterSpacing))))
	spacingY := int(gtx.Dp(unit.Dp(float32(cfg.Font.LineSpacing))))
	key := px*1000000 + spacingX*1000 + spacingY
	if st.measuredPx != key || st.cellW == 0 {
		w, h := st.measureCell(st.th.Shaper, face, px)
		st.cellW, st.cellH = w+float32(spacingX), h+float32(spacingY)
		st.measuredPx = key
	}
	if st.cellW <= 0 || st.cellH <= 0 {
		areaClip.Pop()
		return
	}

	padX := gtx.Dp(unit.Dp(float32(cfg.Padding.X)))
	padY := gtx.Dp(unit.Dp(float32(cfg.Padding.Y)))
	grid := image.Rect(padX, top+padY, max.X-padX, max.Y-padY)
	if grid.Dx() < 1 || grid.Dy() < 1 {
		grid = area
	}
	st.termLeft, st.termTop = grid.Min.X, grid.Min.Y

	cols := int(float32(grid.Dx()) / st.cellW)
	rows := int(float32(grid.Dy()) / st.cellH)
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if tc, tr := term.Size(); tc != cols || tr != rows {
		term.ResizePixels(cols, rows, int(st.cellW), int(st.cellH))
		st.lastTerm = term
	}
	if st.snap.Cols != cols || st.snap.Rows != rows {
		// The next snapshot reflects the new grid dimensions.
		areaClip.Pop()
		return
	}
	paint.Fill(gtx.Ops, gioScreenColor(st.snap.Background))

	background := gioScreenColor(st.snap.Background)
	// Terminal colors come from the terminal theme, never the UI tokens.
	// Selection defaults to the foreground at 30% opacity (the old terminal
	// view's Selection fallback); cursor text defaults to the background.
	selection := gioWithAlpha(gioScreenColor(st.snap.Foreground), 0x4d)
	selText, hasSelText := color.NRGBA{}, false
	cursorText := background
	if th != nil {
		if th.Selection != 0 {
			selection = gioThemeColor(th.Selection)
		}
		if th.SelectionText != 0 {
			selText, hasSelText = gioThemeColor(th.SelectionText), true
		}
		if th.CursorText != 0 {
			cursorText = gioThemeColor(th.CursorText)
		}
	}
	lineW := int(st.cellH / 18)
	if lineW < 1 {
		lineW = 1
	}
	st.cursorBlinkActive = st.snap.CursorVisible && (cfg.CursorBlink || st.snap.CursorBlinking)

	paintCfg := gioRowPaint{
		cellW: st.cellW, cellH: st.cellH, lineW: lineW,
		fontSize: fontSize, face: face,
		selection: selection, selText: selText, hasSelText: hasSelText,
		minimumContrast: cfg.MinimumContrast, background: st.snap.Background,
	}
	st.gioPrepareRows(gioRowStyleKey{
		cols: cols, rows: rows, measuredPx: st.measuredPx,
		palette: st.snap.Palette, paint: paintCfg,
	})
	st.rowFrame++
	if st.rowFrame == 0 {
		st.rowFrame = 1
	}
	var prevKey gioRowKey
	var part uint32
	for y := 0; y < st.snap.Rows; y++ {
		row := st.snap.Cells[y*st.snap.Cols : (y+1)*st.snap.Cols]
		var key gioRowKey
		key, part = gioRowKeyAt(&st.snap, y, prevKey, part)
		prevKey = key
		entry := st.gioLookupRow(key, row)
		if entry == nil {
			entry = st.gioAcquireRowSlot(key)
			entry.key = key
			st.gioRecordRow(gtx, entry, row, paintCfg)
			st.rowBuilds++
		} else {
			st.rowReuses++
		}
		entry.used = st.rowFrame
		rowY := grid.Min.Y + int(float32(y)*st.cellH+0.5)
		off := op.Offset(image.Pt(grid.Min.X, rowY)).Push(gtx.Ops)
		entry.call.Add(gtx.Ops)
		off.Pop()
	}

	st.drawGioCursor(gtx, cfg, grid, face, fontSize, cursorText)
	st.drawGioScrollbar(gtx, t, cfg, term, grid, max)
	areaClip.Pop()
}

func (st *gioState) drawGioCursor(gtx layout.Context, cfg config.Config, grid image.Rectangle, face gfont.Font, fontSize float64, cursorText color.NRGBA) {
	if !st.snap.CursorVisible {
		return
	}
	cx, cy := st.snap.CursorX, st.snap.CursorY
	if cx < 0 || cx >= st.snap.Cols || cy < 0 || cy >= st.snap.Rows {
		return
	}
	if (cfg.CursorBlink || st.snap.CursorBlinking) && (gtx.Now.UnixMilli()/530)%2 == 1 {
		return
	}
	cell := st.snap.Cells[cy*st.snap.Cols+cx]
	cw := int(st.cellW)
	if cell.Wide {
		cw *= 2
	}
	x0 := grid.Min.X + int(float32(cx)*st.cellW)
	y0 := grid.Min.Y + int(float32(cy)*st.cellH)
	ch := int(st.cellH)
	cur := gioScreenColor(st.snap.CursorColor)
	switch cfg.Cursor {
	case "bar":
		bw := int(st.cellW * 0.12)
		if bw < 2 {
			bw = 2
		}
		gioFillRect(gtx.Ops, image.Rect(x0, y0, x0+bw, y0+ch), cur)
	case "underline":
		bh := int(st.cellH * 0.1)
		if bh < 2 {
			bh = 2
		}
		gioFillRect(gtx.Ops, image.Rect(x0, y0+ch-bh, x0+cw, y0+ch), cur)
	default:
		block := image.Rect(x0, y0, x0+cw, y0+ch)
		paint.FillShape(gtx.Ops, cur, clip.Rect(block).Op())
		if strings.TrimSpace(cell.Text) != "" && !cell.Invisible {
			off := op.Offset(image.Pt(x0, y0)).Push(gtx.Ops)
			lbl := material.Label(st.th, unit.Sp(float32(fontSize)), cell.Text)
			lbl.Font = st.gioTerminalFace(face, cell)
			lbl.Color = cursorText
			lbl.MaxLines = 1
			lbl.Layout(gtx)
			off.Pop()
		}
	}
}

// drawGioScrollbar paints a slim thumb at the right edge while the viewport
// has scrollback. It is only an indicator; the wheel scrolls the terminal.
func (st *gioState) drawGioScrollbar(gtx layout.Context, t gioColors, cfg config.Config, term *terminal.Terminal, grid image.Rectangle, max image.Point) {
	if cfg.HideScrollbar {
		return
	}
	info := term.ScrollInfo()
	if info.Total <= info.Len || info.Len <= 0 {
		return
	}
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	trackTop := grid.Min.Y + dp(4)
	trackH := grid.Dy() - dp(8)
	if trackH <= 0 {
		return
	}
	thumbH := trackH * info.Len / info.Total
	if thumbH < dp(24) {
		thumbH = dp(24)
	}
	if thumbH > trackH {
		thumbH = trackH
	}
	maxOff := info.Total - info.Len
	pos := 0
	if maxOff > 0 {
		pos = (trackH - thumbH) * info.Offset / maxOff
	}
	x1 := max.X - dp(4)
	x0 := x1 - dp(4)
	col := gioWithAlpha(t.muted, 110)
	if info.Offset < maxOff {
		col = gioWithAlpha(t.accent, 130)
	}
	gioFillRound(gtx.Ops, image.Rect(x0, trackTop+pos, x1, trackTop+pos+thumbH), dp(2), col)
}
