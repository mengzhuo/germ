package app

// A Gio-native cursor-image row. The old nsgo row opened a file dialog; the
// Gio shell has no portal yet, so the path is editable directly.

import (
	"image"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/mengzhuo/germ/internal/config"
)

func (st *gioState) drawGioCursorImageControl(gtx layout.Context, s *gioSettings, t gioColors, key string, x, y, w, h int) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	ed := s.editors[key]
	if ed == nil {
		ed = new(widget.Editor)
		ed.SingleLine = true
		ed.SetText(st.a.config().CursorImage)
		s.editors[key] = ed
		s.editorText[key] = ed.Text()
	}
	m := st.a.messages().Settings
	clearW := 0
	if ed.Text() != "" {
		clearW = gioMeasureText(gtx, st.th, 12.5, gfont.Medium, m.Clear, dp(120), 1).X + dp(24)
	}
	fw := w - clearW
	if clearW > 0 {
		fw -= dp(8)
	}
	fh := dp(34)
	if fh > h {
		fh = h
	}
	border := t.border
	if gtx.Focused(ed) {
		border = t.accent
	}
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	gioFillRound(gtx.Ops, image.Rect(0, 0, fw, fh), dp(8), t.base)
	gioStrokeRound(gtx.Ops, image.Rect(0, 0, fw, fh), dp(8), 1, border)
	ectx := gtx
	ectx.Constraints = layout.Constraints{Min: image.Pt(fw-20, 0), Max: image.Pt(fw-20, fh-dp(6))}
	eo := op.Offset(image.Pt(10, dp(7))).Push(gtx.Ops)
	es := material.Editor(st.th, ed, "PNG or JPEG path")
	es.TextSize = unit.Sp(13)
	es.Color = t.text
	es.HintColor = t.faint
	es.SelectionColor = gioWithAlpha(t.accent, 0x60)
	es.Layout(ectx)
	eo.Pop()
	off.Pop()
	if txt := ed.Text(); txt != s.editorText[key] {
		s.editorText[key] = txt
		st.a.updateConfig(func(c *config.Config) { c.CursorImage = txt })
	}
	if clearW > 0 {
		c := st.settingClick(key + ":clear")
		bw := clearW
		bh := dp(30)
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(bw, bh))
		clicked := c.Clicked(cctx)
		hover := c.Hovered()
		boff := op.Offset(image.Pt(x+w-bw, y+(fh-bh)/2)).Push(gtx.Ops)
		if hover {
			gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(8), t.hover)
		}
		sz := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, m.Clear, bw-dp(8), 1)
		gioTextAt(gtx, st.th, m.Clear, image.Pt((bw-sz.X)/2, (bh-sz.Y)/2), bw-dp(8), 12.5, gfont.Medium, t.accent, 1)
		c.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(bw, bh)} })
		boff.Pop()
		if clicked {
			ed.SetText("")
			s.editorText[key] = ""
			st.a.updateConfig(func(c *config.Config) { c.CursorImage = "" })
		}
	}
}
