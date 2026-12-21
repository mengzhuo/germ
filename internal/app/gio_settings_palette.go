package app

// A native Gio palette editor for the ANSI 16 colors: 16 swatches, restore and
// follow actions, and a hex editor for one swatch.

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	core "github.com/mengzhuo/germ/internal/settingsui"
)

type gioColorEdit struct {
	index   int
	ed      widget.Editor
	invalid bool
	scrim   widget.Clickable
	blocker widget.Clickable
	cancel  widget.Clickable
	apply   widget.Clickable
}

// gioThemeColor converts a terminal/settingsui colour (0xRRGGBBAA) to
// image/color.NRGBA: red is the high byte, alpha the low byte.
func gioThemeColor[T ~uint32](c T) color.NRGBA {
	u := uint32(c)
	return color.NRGBA{R: uint8(u >> 24), G: uint8(u >> 16), B: uint8(u >> 8), A: uint8(u)}
}

func (st *gioState) openGioColorEdit(s *gioSettings, index int) {
	dark := !st.gioLight()
	pc := st.a.effectivePalette(dark)
	e := &gioColorEdit{index: index}
	e.ed.SingleLine = true
	e.ed.SetText(paletteHex(pc[index]))
	s.colorEdit = e
}

// drawGioPaletteControl draws the 16 swatches and the two palette actions.
func (st *gioState) drawGioPaletteControl(gtx layout.Context, s *gioSettings, t gioColors, key string, x, y, w, h int) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	dark := !st.gioLight()
	pc := st.a.effectivePalette(dark)
	gap := dp(8)
	cols := 8
	sw := (w - gap*(cols-1)) / cols
	sh := dp(26)
	for i := 0; i < 16; i++ {
		cx, cy := i%cols, i/cols
		r := image.Rect(x+cx*(sw+gap), y+cy*(sh+gap), x+cx*(sw+gap)+sw, y+cy*(sh+gap)+sh)
		c := st.settingClick(key + ":well:" + strconv.Itoa(i))
		cctx := gtx
		cctx.Constraints = layout.Exact(r.Size())
		clicked := c.Clicked(cctx)
		hover := c.Hovered()
		off := op.Offset(r.Min).Push(gtx.Ops)
		gioFillRound(gtx.Ops, image.Rect(0, 0, sw, sh), dp(6), gioThemeColor(pc[i]))
		bc := t.border
		if hover {
			bc = t.text
		}
		gioStrokeRound(gtx.Ops, image.Rect(0, 0, sw, sh), dp(6), 1, bc)
		c.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: r.Size()} })
		off.Pop()
		if clicked {
			st.openGioColorEdit(s, i)
		}
	}
	by := y + 2*sh + gap + dp(10)
	m := st.a.messages().Settings
	btn := func(text, clickKey string, press func()) {
		tw := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, text, 1<<20, 1).X
		bw := tw + dp(24)
		bh := dp(28)
		if by+bh > y+h {
			return
		}
		c := st.settingClick(clickKey)
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(bw, bh))
		clicked := c.Clicked(cctx)
		hover := c.Hovered()
		off := op.Offset(image.Pt(x, by)).Push(gtx.Ops)
		gioStrokeRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(8), 1, t.border)
		if hover {
			gioFillRound(gtx.Ops, image.Rect(0, 0, bw, bh), dp(8), t.hover)
		}
		sz := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, text, bw-dp(8), 1)
		gioTextAt(gtx, st.th, text, image.Pt((bw-sz.X)/2, (bh-sz.Y)/2), bw-dp(8), 12.5, gfont.Medium, t.accent, 1)
		c.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(bw, bh)} })
		off.Pop()
		if clicked {
			press()
		}
		x += bw + dp(8)
	}
	btn(m.PaletteStandard, key+":standard", st.a.restoreStandardPalette)
	btn(m.PaletteFollow, key+":follow", st.a.followThemePalette)
}

// drawGioColorEdit draws the hex editor for one ANSI swatch.
func (st *gioState) drawGioColorEdit(gtx layout.Context, s *gioSettings) {
	e := s.colorEdit
	if e == nil {
		return
	}
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	t := st.gioColorsFor()
	m := st.a.messages().Settings
	max := gtx.Constraints.Max

	paint.Fill(gtx.Ops, color.NRGBA{A: 140})
	if e.scrim.Clicked(gtx) {
		s.colorEdit = nil
		return
	}
	e.scrim.Layout(gtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: max} })

	pw, ph := dp(420), dp(220)
	if pw > max.X-dp(40) {
		pw = max.X - dp(40)
	}
	if ph > max.Y-dp(40) {
		ph = max.Y - dp(40)
	}
	rect := image.Rect((max.X-pw)/2, (max.Y-ph)/2, (max.X-pw)/2+pw, (max.Y-ph)/2+ph)
	gioFillRound(gtx.Ops, gioExpand(rect, dp(8)), dp(22), color.NRGBA{A: 50})
	gioFillRound(gtx.Ops, rect, dp(12), t.overlay)
	gioStrokeRound(gtx.Ops, rect, dp(12), 1, t.borderStrong)

	bd := gtx
	bd.Constraints = layout.Exact(rect.Size())
	e.blocker.Clicked(bd)
	boff := op.Offset(rect.Min).Push(gtx.Ops)
	e.blocker.Layout(bd, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: rect.Size()} })
	boff.Pop()

	gioTextAt(gtx, st.th, fmt.Sprintf("ANSI %d", e.index), image.Pt(rect.Min.X+dp(22), rect.Min.Y+dp(16)), pw-dp(44), 16, gfont.SemiBold, t.text, 1)

	dark := !st.gioLight()
	pc := st.a.effectivePalette(dark)
	text := strings.TrimSpace(e.ed.Text())
	preview := gioThemeColor(pc[e.index])
	e.invalid = false
	if parsed, err := core.ParseColor(text); err == nil {
		preview = gioThemeColor(parsed)
	} else {
		e.invalid = true
	}
	prev := image.Rect(rect.Min.X+dp(22), rect.Min.Y+dp(52), rect.Min.X+dp(22)+dp(62), rect.Min.Y+dp(52)+dp(62))
	gioFillRound(gtx.Ops, prev, dp(8), preview)
	gioStrokeRound(gtx.Ops, prev, dp(8), 1, t.border)

	field := image.Rect(rect.Min.X+dp(96), rect.Min.Y+dp(62), rect.Max.X-dp(22), rect.Min.Y+dp(96))
	border := t.border
	if gtx.Focused(&e.ed) {
		border = t.accent
	}
	if e.invalid {
		border = gioEnsureContrast(gioRGB(0xe0, 0x6c, 0x75), t.overlay, 4.5)
	}
	gioFillRound(gtx.Ops, field, dp(8), t.base)
	gioStrokeRound(gtx.Ops, field, dp(8), 1, border)
	ectx := gtx
	ectx.Constraints = layout.Constraints{Min: image.Pt(field.Dx()-24, 0), Max: image.Pt(field.Dx()-24, field.Dy()-8)}
	eo := op.Offset(image.Pt(field.Min.X+12, field.Min.Y+7)).Push(gtx.Ops)
	es := material.Editor(st.th, &e.ed, "#RRGGBB")
	es.TextSize = unit.Sp(14)
	es.Color = t.text
	es.HintColor = t.faint
	es.SelectionColor = gioWithAlpha(t.accent, 0x60)
	es.Layout(ectx)
	eo.Pop()

	msgY := rect.Min.Y + dp(106)
	if e.invalid {
		gioTextAt(gtx, st.th, m.InvalidColor, image.Pt(rect.Min.X+dp(96), msgY), pw-dp(118), 11.5, gfont.Normal, gioEnsureContrast(gioRGB(0xe0, 0x6c, 0x75), t.overlay, 4.5), 2)
	}

	// Buttons, right aligned along the bottom.
	by := rect.Max.Y - dp(46)
	applyText := m.Apply
	applyW := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, applyText, dp(120), 1).X + dp(26)
	applyRect := image.Rect(rect.Max.X-dp(22)-applyW, by, rect.Max.X-dp(22), by+dp(30))
	ac := &e.apply
	actx := gtx
	actx.Constraints = layout.Exact(applyRect.Size())
	applyClicked := ac.Clicked(actx)
	applyHover := ac.Hovered()
	aoff := op.Offset(applyRect.Min).Push(gtx.Ops)
	gioFillRound(gtx.Ops, image.Rect(0, 0, applyRect.Dx(), applyRect.Dy()), dp(8), t.accent)
	if applyHover {
		gioFillRound(gtx.Ops, image.Rect(0, 0, applyRect.Dx(), applyRect.Dy()), dp(8), t.hover)
	}
	asz := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, applyText, applyRect.Dx()-20, 1)
	gioTextAt(gtx, st.th, applyText, image.Pt((applyRect.Dx()-asz.X)/2, (applyRect.Dy()-asz.Y)/2), applyRect.Dx()-20, 12.5, gfont.Medium, t.onAccent, 1)
	ac.Layout(actx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: applyRect.Size()} })
	aoff.Pop()

	cancelText := m.Cancel
	cancelW := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, cancelText, dp(120), 1).X + dp(26)
	cancelRect := image.Rect(applyRect.Min.X-dp(8)-cancelW, by, applyRect.Min.X-dp(8), by+dp(30))
	cc := &e.cancel
	cctx2 := gtx
	cctx2.Constraints = layout.Exact(cancelRect.Size())
	cancelClicked := cc.Clicked(cctx2)
	cancelHover := cc.Hovered()
	coff := op.Offset(cancelRect.Min).Push(gtx.Ops)
	if cancelHover {
		gioFillRound(gtx.Ops, image.Rect(0, 0, cancelRect.Dx(), cancelRect.Dy()), dp(8), t.hover)
	}
	ccol := t.text
	csz := gioMeasureText(gtx, st.th, 12.5, gfont.Medium, cancelText, cancelRect.Dx()-20, 1)
	gioTextAt(gtx, st.th, cancelText, image.Pt((cancelRect.Dx()-csz.X)/2, (cancelRect.Dy()-csz.Y)/2), cancelRect.Dx()-20, 12.5, gfont.Medium, ccol, 1)
	cc.Layout(cctx2, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: cancelRect.Size()} })
	coff.Pop()

	if cancelClicked {
		s.colorEdit = nil
		return
	}
	if applyClicked {
		if e.invalid {
			return
		}
		if parsed, err := core.ParseColor(text); err == nil {
			st.a.setPaletteColor(dark, e.index, parsed)
			s.colorEdit = nil
		}
	}
}
