package app

// The Gio select dropdown: a list anchored to the select field that opened it.
// Long lists (themes, installed fonts) get a search field at the top of the
// same popup. It is not a centered dialog and does not dim the window.

import (
	"image"
	"image/color"
	"strings"

	gfont "gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
)

type gioPickEntry struct {
	option int // index into p.options, or -1 for the clear/default row
}

// gioPickerBounds places a dropdown just below its select field, or just
// above it when the space below is smaller. It is kept inside max with margin.
func gioPickerBounds(anchor image.Rectangle, width, desired int, max image.Point, gap, margin int) image.Rectangle {
	if width < 1 {
		width = 1
	}
	if width > max.X-2*margin {
		width = max.X - 2*margin
	}
	if width < 1 {
		width = 1
	}
	x := anchor.Min.X
	if x+width > max.X-margin {
		x = max.X - margin - width
	}
	if x < margin {
		x = margin
	}
	below := max.Y - margin - (anchor.Max.Y + gap)
	above := anchor.Min.Y - gap - margin
	useBelow := below >= above
	room := below
	if !useBelow {
		room = above
	}
	h := desired
	if room < 1 {
		room = 1
	}
	if h > room {
		h = room
	}
	if h > max.Y-2*margin {
		h = max.Y - 2*margin
	}
	if h < 1 {
		h = 1
	}
	top := anchor.Max.Y + gap
	if !useBelow {
		top = anchor.Min.Y - gap - h
	}
	if top+h > max.Y-margin {
		top = max.Y - margin - h
	}
	if top < margin {
		top = margin
	}
	return image.Rect(x, top, x+width, top+h)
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

	// Invisible full-window catcher: a click outside closes the dropdown.
	if p.scrim.Clicked(gtx) {
		st.settings.picker = nil
		return
	}
	p.scrim.Layout(gtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: max} })

	// Filter and lay out the rows before sizing the popup.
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
	if len(entries) == 0 {
		contentH = dp(36)
	}
	searchH := 0
	if p.searchable {
		searchH = dp(40)
	}
	desired := contentH + searchH + dp(12)
	if desired > dp(380) {
		desired = dp(380)
	}
	pw := p.anchor.Dx()
	if pw < dp(200) {
		pw = dp(200)
	}
	if pw > dp(360) {
		pw = dp(360)
	}
	if pw > max.X-2*dp(8) {
		pw = max.X - 2*dp(8)
	}
	rect := gioPickerBounds(p.anchor, pw, desired, max, dp(4), dp(8))
	p.rect = rect
	rad := dp(10)
	gioFillRound(gtx.Ops, gioExpand(rect, dp(3)), rad+dp(3), color.NRGBA{A: 55})
	gioFillRound(gtx.Ops, rect, rad, t.overlay)
	gioStrokeRound(gtx.Ops, rect, rad, 1, t.borderStrong)

	// Clicks on the popup must not dismiss it through the scrim behind it.
	bd := gtx
	bd.Constraints = layout.Exact(rect.Size())
	p.blocker.Clicked(bd)
	boff := op.Offset(rect.Min).Push(gtx.Ops)
	p.blocker.Layout(bd, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: rect.Size()} })
	boff.Pop()

	listTop := rect.Min.Y + dp(6)
	if p.searchable {
		searchRect := image.Rect(rect.Min.X+dp(8), rect.Min.Y+dp(6), rect.Max.X-dp(8), rect.Min.Y+dp(38))
		st.drawGioSearchField(gtx, &p.editor, t, p.searchPlaceholder, searchRect)
		listTop = searchRect.Max.Y + dp(6)
		gioFillRect(gtx.Ops, image.Rect(rect.Min.X+dp(8), listTop-dp(4), rect.Max.X-dp(8), listTop-dp(3)), t.border)
	}
	listBottom := rect.Max.Y - dp(6)
	viewH := listBottom - listTop
	if viewH < dp(30) {
		viewH = dp(30)
	}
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

	list := image.Rect(rect.Min.X+dp(4), listTop, rect.Max.X-dp(4), listBottom)
	listClip := clip.Rect(list).Push(gtx.Ops)
	if len(entries) == 0 {
		empty := p.empty
		if empty == "" {
			empty = "—"
		}
		gioTextAt(gtx, st.th, empty, image.Pt(list.Min.X+dp(14), listTop+dp(8)), list.Dx()-dp(28), 13, gfont.Normal, t.muted, 2)
	}
	chosen, chosenClear := -1, false
	y := listTop - p.scroll
	for i := range entries {
		if y+rowH <= listTop || y >= listBottom {
			y += rowH
			continue
		}
		e := entries[i]
		rowW := list.Dx()
		click := &p.rowClicks[i]
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(rowW, rowH))
		clicked := click.Clicked(cctx)
		hover := click.Hovered()
		off := op.Offset(image.Pt(list.Min.X, y)).Push(gtx.Ops)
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
	st.gioScrollCatcher(gtx, list)

	if chosenClear {
		p.onClear()
		st.settings.picker = nil
		return
	}
	if chosen >= 0 {
		p.onChoose(p.options[chosen].Value)
		st.settings.picker = nil
	}
}
