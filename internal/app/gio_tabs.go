package app

// The redesigned Gio tab strip: theme-tinted tabs with a connected active
// tab, measured widths, close affordances, hover states and overflow that
// keeps the active tab in view.

import (
	"image"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const gioTabBarHeight = 44

func gioTabNaturalWidth(gtx layout.Context, th *material.Theme, label string) int {
	tw := gioMeasureText(gtx, th, 12.5, gfont.Medium, label, 1<<20, 1).X
	w := gtx.Dp(unit.Dp(14)) + tw + gtx.Dp(unit.Dp(6)) + gtx.Dp(unit.Dp(22)) + gtx.Dp(unit.Dp(8))
	if lo, hi := gtx.Dp(unit.Dp(96)), gtx.Dp(unit.Dp(232)); w < lo {
		w = lo
	} else if w > hi {
		w = hi
	}
	return w
}

// tabStrip draws the tab bar and handles its clicks. It returns its height.
func (st *gioState) tabStrip(gtx layout.Context) int {
	views, active := st.a.snapshot()
	for len(st.tabClicks) < len(views) {
		st.tabClicks = append(st.tabClicks, widget.Clickable{})
	}
	for len(st.closeClicks) < len(views) {
		st.closeClicks = append(st.closeClicks, widget.Clickable{})
	}
	t := st.gioColorsFor()
	maxW := gtx.Constraints.Max.X
	barH := gtx.Dp(unit.Dp(gioTabBarHeight))
	m := st.a.messages()

	// The bar is a quiet band just off the terminal's background, with a
	// hairline where the terminal begins. The active tab covers the hairline.
	gioFillRect(gtx.Ops, image.Rect(0, 0, maxW, barH), t.bar)
	gioHairline(gtx.Ops, 0, maxW, barH-1, 1, t.border)

	// Right-facing controls: settings icon, then new-tab.
	btn := gtx.Dp(unit.Dp(30))
	sbX := maxW - gtx.Dp(unit.Dp(8)) - btn
	sbY := (barH - btn) / 2
	plusX := sbX - gtx.Dp(unit.Dp(2)) - btn
	plusY := sbY

	left := gtx.Dp(unit.Dp(8))
	gutter := gtx.Dp(unit.Dp(4))
	avail := plusX - gutter - left
	gap := gtx.Dp(unit.Dp(2))

	widths := make([]int, len(views))
	total := 0
	for i := range views {
		widths[i] = gioTabNaturalWidth(gtx, st.th, views[i].label(i))
		total += widths[i]
		if i > 0 {
			total += gap
		}
	}
	if len(views) > 0 && total > avail {
		per := (avail - gap*(len(views)-1)) / len(views)
		minW := gtx.Dp(unit.Dp(72))
		if per < minW {
			per = minW
		}
		for i := range widths {
			if widths[i] > per {
				widths[i] = per
			}
		}
		total = 0
		for i := range widths {
			total += widths[i]
			if i > 0 {
				total += gap
			}
		}
	}
	offset := 0
	if total > avail && active >= 0 && active < len(views) {
		start, end := 0, 0
		for i := 0; i <= active; i++ {
			if i > 0 {
				start += gap
			}
			if i < active {
				start += widths[i]
			}
		}
		end = start + widths[active]
		if end > avail {
			offset = end - avail
		}
		if start-offset < 0 {
			offset = start
		}
	}

	clipArea := clip.Rect(image.Rect(left, 0, avail+left, barH)).Push(gtx.Ops)
	clickedTab, clickedClose := -1, -1
	x := left - offset
	for i := range views {
		w := widths[i]
		if x+w > left && x < avail+left {
			st.tabButton(gtx, views[i], i, i == active, x, gtx.Dp(unit.Dp(5)), w, barH-gtx.Dp(unit.Dp(5)), &clickedTab, &clickedClose, t)
		}
		x += w + gap
	}
	clipArea.Pop()

	// New tab.
	plusGtx := gtx
	plusGtx.Constraints = layout.Exact(image.Pt(btn, btn))
	plusClicked := st.addClick.Clicked(plusGtx)
	plusHover := st.addClick.Hovered()
	plusOff := op.Offset(image.Pt(plusX, plusY)).Push(gtx.Ops)
	if plusHover {
		gioFillRound(gtx.Ops, image.Rect(0, 0, btn, btn), gtx.Dp(unit.Dp(8)), t.hover)
	}
	pc := t.muted
	if plusHover {
		pc = t.text
	}
	gioIconPlus(gtx.Ops, image.Rect(0, 0, btn, btn), pc, 1.6)
	st.addClick.Layout(plusGtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(btn, btn)} })
	plusOff.Pop()

	// Settings: the sliders icon.
	sbGtx := gtx
	sbGtx.Constraints = layout.Exact(image.Pt(btn, btn))
	sbClicked := st.settingsButton.Clicked(sbGtx)
	sbHover := st.settingsButton.Hovered()
	sbOff := op.Offset(image.Pt(sbX, sbY)).Push(gtx.Ops)
	if sbHover {
		gioFillRound(gtx.Ops, image.Rect(0, 0, btn, btn), gtx.Dp(unit.Dp(8)), t.hover)
	}
	sc := t.muted
	if sbHover {
		sc = t.text
	}
	gioIconSliders(gtx.Ops, image.Rect(4, 4, btn-4, btn-4), sc, 1.5)
	st.settingsButton.Layout(sbGtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(btn, btn)} })
	sbOff.Pop()

	if plusHover {
		st.tipText = m.NewTab + "  " + gioShortcutText("ctrl+shift+t")
		st.tipX = plusX + btn/2
	} else if sbHover {
		st.tipText = m.Settings.Title + "  " + gioShortcutText("ctrl+,")
		st.tipX = sbX + btn/2
	}

	if clickedClose >= 0 {
		_ = st.a.closeAt(clickedClose)
	} else if clickedTab >= 0 {
		st.a.Activate(clickedTab)
	}
	if plusClicked {
		st.a.Open()
	}
	if sbClicked {
		st.openGioSettings()
	}
	return barH
}

func (st *gioState) tabButton(gtx layout.Context, tv tabView, index int, active bool, x, y, w, h int, clickedTab, clickedClose *int, t gioColors) {
	click := &st.tabClicks[index]
	closeClick := &st.closeClicks[index]
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(w, h))
	if click.Clicked(cgtx) && !active {
		*clickedTab = index
	}
	if closeClick.Clicked(cgtx) {
		*clickedClose = index
	}
	hovered := click.Hovered()
	closeHovered := closeClick.Hovered()

	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer off.Pop()
	radius := gtx.Dp(unit.Dp(8))
	// The active tab is a raised UI chip, not a colour sampled from the
	// terminal: the UI theme and the terminal theme are separate.
	if active {
		defer clip.UniformRRect(image.Rect(0, 0, w, h), radius).Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, t.raised)
	} else if hovered {
		defer clip.UniformRRect(image.Rect(0, 0, w, h), radius).Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, t.hover)
	}

	click.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		if active {
			gioFillRound(gtx.Ops, image.Rect(12, h-gtx.Dp(unit.Dp(5)), w-12, h-gtx.Dp(unit.Dp(3))), 1, t.accent)
		}
		textCol := t.muted
		weight := gfont.Normal
		if active {
			textCol = t.text
			weight = gfont.Medium
		} else if hovered {
			textCol = t.text
		}
		label := tv.label(index)
		maxText := w - 14 - 8 - 22 - 4
		if maxText < 12 {
			maxText = 12
		}
		sz := gioMeasureText(gtx, st.th, 12.5, weight, label, maxText, 1)
		yy := (h - sz.Y) / 2
		gioTextAt(gtx, st.th, label, image.Pt(14, yy), maxText, 12.5, weight, textCol, 1)

		cs := gtx.Dp(unit.Dp(22))
		cx := w - 8 - cs
		cy := (h - cs) / 2
		cctx := gtx
		cctx.Constraints = layout.Exact(image.Pt(cs, cs))
		coff := op.Offset(image.Pt(cx, cy)).Push(gtx.Ops)
		defer coff.Pop()
		if closeHovered {
			gioFillCircle(gtx.Ops, image.Rect(1, 1, cs-1, cs-1), t.hover)
		}
		if active || hovered || closeHovered {
			xc := t.faint
			if active {
				xc = t.muted
			}
			if closeHovered {
				xc = t.text
			}
			gioIconCross(gtx.Ops, image.Rect(0, 0, cs, cs), xc, 1.5)
		}
		closeClick.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(cs, cs)} })
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}
