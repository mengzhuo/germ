package app

// The Gio empty state: what the window shows after its last tab closes.

import (
	"image"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func (st *gioState) drawGioEmptyState(gtx layout.Context, top int) {
	if st.activeTerminal() != nil {
		return
	}
	m := st.a.messages()
	if m.NoSessions == "" {
		return
	}
	t := st.gioColorsFor()
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	max := gtx.Constraints.Max
	cx := max.X / 2
	cy := top + (max.Y-top)/2
	logo := image.Rect(cx-dp(32), cy-dp(118), cx+dp(32), cy-dp(54))
	gioFillRound(gtx.Ops, logo, dp(18), t.accentSoft)
	gsize := gioMeasureText(gtx, st.th, 30, gfont.SemiBold, "G", logo.Dx(), 1)
	gioTextAt(gtx, st.th, "G", image.Pt(cx-gsize.X/2, logo.Min.Y+(logo.Dy()-gsize.Y)/2), logo.Dx(), 30, gfont.SemiBold, t.accent, 1)

	msg := m.NoSessions
	sz := gioMeasureText(gtx, st.th, 17, gfont.Medium, msg, max.X-dp(80), 2)
	gioTextAt(gtx, st.th, msg, image.Pt(cx-sz.X/2, cy-dp(22)), max.X-dp(80), 17, gfont.Medium, t.text, 2)

	label := m.NewSession
	tw := gioMeasureText(gtx, st.th, 13, gfont.Medium, label, dp(200), 1).X
	bw, bh := tw+dp(32), dp(34)
	br := image.Rect(cx-bw/2, cy+dp(22), cx-bw/2+bw, cy+dp(22)+bh)
	cctx := gtx
	cctx.Constraints = layout.Exact(br.Size())
	clicked := st.emptyNewClick.Clicked(cctx)
	hover := st.emptyNewClick.Hovered()
	off := op.Offset(br.Min).Push(gtx.Ops)
	gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(9), t.accent)
	if hover {
		gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(9), t.hover)
	}
	tsz := gioMeasureText(gtx, st.th, 13, gfont.Medium, label, bw-dp(16), 1)
	gioTextAt(gtx, st.th, label, image.Pt((bw-tsz.X)/2, (bh-tsz.Y)/2), bw-dp(16), 13, gfont.Medium, t.onAccent, 1)
	st.emptyNewClick.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: br.Size()} })
	off.Pop()
	if clicked {
		st.a.Open()
	}
}
