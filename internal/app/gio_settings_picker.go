package app

// The Gio select picker: a searchable modal list used by every select field.
// It replaces click-to-cycle for long lists (617 themes, installed fonts).

import (
	"image"
	"image/color"
	"strings"

	gfont "gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

type gioPickEntry struct {
	option int // index into p.options, or -1 for the clear/default row
}

func (st *gioState) drawGioPicker(gtx layout.Context, p *gioPicker, t gioColors) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	max := gtx.Constraints.Max
	if p.searchable {
		if q := p.editor.Text(); q != p.query {
			p.query = q
			p.scroll = 0
			p.rowClicks = nil
		}
		gtx.Execute(key.FocusCmd{Tag: &p.editor})
	}

	paint.Fill(gtx.Ops, color.NRGBA{A: 120})
	if p.scrim.Clicked(gtx) {
		st.settings.picker = nil
		return
	}
	p.scrim.Layout(gtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: max} })

	pw := max.X - dp(80)
	if pw > dp(520) {
		pw = dp(520)
	}
	if pw < 240 {
		pw = max.X - dp(24)
	}
	ph := max.Y - dp(120)
	if ph > dp(560) {
		ph = dp(560)
	}
	if ph < 180 {
		ph = max.Y - dp(24)
	}
	if pw < 1 {
		pw = 1
	}
	if ph < 1 {
		ph = 1
	}
	rect := image.Rect((max.X-pw)/2, (max.Y-ph)/2, (max.X-pw)/2+pw, (max.Y-ph)/2+ph)
	rad := dp(14)
	gioFillRound(gtx.Ops, gioExpand(rect, dp(8)), rad+dp(8), color.NRGBA{A: 60})
	gioFillRound(gtx.Ops, rect, rad, t.overlay)
	gioStrokeRound(gtx.Ops, rect, rad, 1, t.borderStrong)

	// Clicks on the panel must not dismiss it through the scrim behind it.
	bd := gtx
	bd.Constraints = layout.Exact(rect.Size())
	p.blocker.Clicked(bd)
	boff := op.Offset(rect.Min).Push(gtx.Ops)
	p.blocker.Layout(bd, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: rect.Size()} })
	boff.Pop()

	pclip := clip.UniformRRect(rect, rad).Push(gtx.Ops)
	titleMax := pw - dp(22) - dp(44)
	gioTextAt(gtx, st.th, p.title, image.Pt(rect.Min.X+dp(22), rect.Min.Y+dp(18)), titleMax, 17, gfont.SemiBold, t.text, 1)

	closeS := dp(28)
	closeCctx := gtx
	closeCctx.Constraints = layout.Exact(image.Pt(closeS, closeS))
	closeClicked := p.close.Clicked(closeCctx)
	closeHover := p.close.Hovered()
	coff := op.Offset(image.Pt(rect.Max.X-dp(22)-closeS, rect.Min.Y+dp(14))).Push(gtx.Ops)
	if closeHover {
		gioFillCircle(gtx.Ops, image.Rect(1, 1, closeS-1, closeS-1), t.hover)
	}
	xc := t.muted
	if closeHover {
		xc = t.text
	}
	gioIconCross(gtx.Ops, image.Rect(0, 0, closeS, closeS), xc, 1.5)
	p.close.Layout(closeCctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(closeS, closeS)} })
	coff.Pop()
	if closeClicked {
		pclip.Pop()
		st.settings.picker = nil
		return
	}

	listTop := rect.Min.Y + dp(56)
	if p.searchable {
		searchRect := image.Rect(rect.Min.X+dp(22), rect.Min.Y+dp(50), rect.Max.X-dp(22), rect.Min.Y+dp(84))
		st.drawGioSearchField(gtx, &p.editor, t, p.searchPlaceholder, searchRect)
		listTop = rect.Min.Y + dp(96)
	}
	gioFillRect(gtx.Ops, image.Rect(rect.Min.X+dp(16), listTop-dp(8), rect.Max.X-dp(16), listTop-dp(7)), t.border)
	listBottom := rect.Max.Y - dp(16)
	viewH := listBottom - listTop
	if viewH < dp(40) {
		viewH = dp(40)
	}

	// Filter and lay out the rows.
	q := strings.ToLower(strings.TrimSpace(p.query))
	var entries []gioPickEntry
	if p.onClear != nil && q == "" {
		entries = append(entries, gioPickEntry{option: -1})
	}
	for i := range p.options {
		label := gioOptionLabel(p.options[i])
		if q != "" && !strings.Contains(strings.ToLower(label), q) {
			continue
		}
		entries = append(entries, gioPickEntry{option: i})
	}
	if len(p.rowClicks) < len(entries) {
		p.rowClicks = append(p.rowClicks, make([]widget.Clickable, len(entries)-len(p.rowClicks))...)
	}
	rowH := dp(34)
	contentH := len(entries) * rowH
	maxScroll := contentH - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if p.scroll < 0 {
		p.scroll = 0
	}
	if p.scroll > maxScroll {
		p.scroll = maxScroll
	}

	chosen, chosenClear := -1, false
	if len(entries) == 0 {
		empty := p.empty
		if empty == "" {
			empty = "—"
		}
		gioTextAt(gtx, st.th, empty, image.Pt(rect.Min.X+dp(22), listTop+dp(16)), pw-dp(44), 13, gfont.Normal, t.muted, 2)
	}
	listClip := clip.Rect(image.Rect(rect.Min.X+dp(8), listTop, rect.Max.X-dp(8), listBottom)).Push(gtx.Ops)
	y := listTop - p.scroll
	for i := range entries {
		if y+rowH <= listTop || y >= listBottom {
			y += rowH
			continue
		}
		e := entries[i]
		rowW := pw - dp(16)
		click := &p.rowClicks[i]
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(rowW, rowH))
		clicked := click.Clicked(cctx)
		hover := click.Hovered()
		off := op.Offset(image.Pt(rect.Min.X+dp(8), y)).Push(gtx.Ops)
		if e.option < 0 {
			if hover {
				gioFillRound(gtx.Ops, image.Rect(dp(4), 1, rowW-dp(4), rowH-1), dp(7), t.hover)
			}
			label := p.placeholder
			if label == "" {
				label = "—"
			}
			gioTextAt(gtx, st.th, label, image.Pt(dp(14), dp(8)), rowW-dp(28), 13, gfont.Normal, t.text, 1)
		} else {
			o := p.options[e.option]
			label := gioOptionLabel(o)
			disabled := o.Disabled != nil && o.Disabled()
			selected := o.Value == p.value
			lc := t.text
			wt := gfont.Normal
			if selected {
				gioFillRound(gtx.Ops, image.Rect(dp(4), 1, rowW-dp(4), rowH-1), dp(7), t.accentSoft)
				lc = t.accent
				wt = gfont.Medium
			} else if hover && !disabled {
				gioFillRound(gtx.Ops, image.Rect(dp(4), 1, rowW-dp(4), rowH-1), dp(7), t.hover)
			}
			if disabled {
				lc = t.faint
			}
			gioTextAt(gtx, st.th, label, image.Pt(dp(14), dp(8)), rowW-dp(48), 13, wt, lc, 1)
			if selected {
				gioIconCheck(gtx.Ops, image.Rect(rowW-dp(32), dp(8), rowW-dp(12), rowH-dp(8)), t.accent, 1.6)
			}
			if clicked && !disabled {
				chosen = e.option
			}
		}
		click.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(rowW, rowH)} })
		off.Pop()
		if e.option < 0 && clicked {
			chosenClear = true
		}
		if chosen >= 0 {
			break
		}
		y += rowH
	}
	listClip.Pop()

	if contentH > viewH && viewH > 0 {
		thumbH := viewH * viewH / contentH
		if thumbH < dp(24) {
			thumbH = dp(24)
		}
		yy := listTop
		if maxScroll > 0 {
			yy += (viewH - thumbH) * p.scroll / maxScroll
		}
		gioFillRound(gtx.Ops, image.Rect(rect.Max.X-dp(10), yy, rect.Max.X-dp(6), yy+thumbH), dp(2), gioWithAlpha(t.accent, 120))
	}

	pclip.Pop()
	st.gioScrollCatcher(gtx, image.Rect(rect.Min.X+dp(8), listTop, rect.Max.X-dp(8), listBottom))

	if chosenClear {
		p.onClear()
		st.settings.picker = nil
		return
	}
	if chosen >= 0 {
		value := p.options[chosen].Value
		p.onChoose(value)
		st.settings.picker = nil
	}
}
