package app

// The redesigned Gio tab strip: theme-tinted tabs with a connected active
// tab, measured widths, close affordances, hover states and overflow that
// keeps the active tab in view.

import (
	"image"
	"image/color"

	gfont "gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const gioTabBarHeight = 40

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
	// Sample the page color the terminal actually paints (the snapshot's
	// resolved background, including OSC 11 overrides). The active tab sits
	// flush against the page, so its chip uses that same color; the theme
	// fallback covers the first frame before a snapshot exists.
	activeBG := st.gioActiveTabBackground(t)

	// The native title bar is off (gio.Decorated(false)); this strip is the
	// titlebar. Chrome-style window buttons sit at the far right, then the
	// app controls (new tab, settings) to their left.
	btn := gtx.Dp(unit.Dp(26))
	winW := gtx.Dp(unit.Dp(36))
	closeX := maxW - winW
	maxX := closeX - winW
	minX := maxX - winW
	sbX := minX - gtx.Dp(unit.Dp(6)) - btn
	sbY := (barH - btn) / 2

	left := gtx.Dp(unit.Dp(8))
	gutter := gtx.Dp(unit.Dp(4))
	gap := gtx.Dp(unit.Dp(2))
	// Tabs are measured first; the new-tab button follows the last tab.
	// Reserve its own slot so overflowing tabs stop before it instead of
	// pushing it into the settings button.
	avail := sbX - gutter - left
	if avail > btn+gap {
		avail -= btn + gap
	} else if avail < 0 {
		avail = 0
	}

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

	plusX := left + total + gap
	plusY := sbY
	if total > avail {
		plusX = left + avail + gap
	}
	if plusX+btn > sbX-gutter {
		plusX = sbX - gutter - btn
	}
	if plusX < left {
		plusX = left
	}
	st.addButton = image.Rect(plusX, plusY, plusX+btn, plusY+btn)

	var blocked []image.Rectangle // horizontal space reserved for real controls
	clipArea := clip.Rect(image.Rect(left, 0, avail+left, barH)).Push(gtx.Ops)
	clickedTab, clickedClose := -1, -1
	x := left - offset
	for i := range views {
		w := widths[i]
		if x+w > left && x < avail+left {
			blocked = append(blocked, image.Rect(max(x, left), 0, min(x+w, avail+left), barH))
			st.tabButton(gtx, views[i], i, i == active, x, gtx.Dp(unit.Dp(4)), w, barH-gtx.Dp(unit.Dp(4)), &clickedTab, &clickedClose, t, activeBG)
		}
		x += w + gap
	}
	clipArea.Pop()
	blocked = append(blocked,
		image.Rect(plusX, 0, plusX+btn, barH),
		image.Rect(sbX, 0, sbX+btn, barH),
		image.Rect(minX, 0, maxX, barH),
		image.Rect(maxX, 0, closeX, barH),
		image.Rect(closeX, 0, maxW, barH),
	)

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
	st.drawGioIcon(gtx, gioIconKindPlus, image.Rect(2, 2, btn-2, btn-2), pc, 1.4, false)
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
	st.drawGioIcon(gtx, gioIconKindSliders, image.Rect(3, 3, btn-3, btn-3), sc, 1.3, false)
	st.settingsButton.Layout(sbGtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(btn, btn)} })
	sbOff.Pop()

	// Window buttons: real Gio clickables plus an ActionInputOp so the OS hit
	// test recognises them as client areas (not as the draggable caption).
	windowButton := func(c *widget.Clickable, x int, action system.Action, close bool, icon gioIconKind) bool {
		ctx := gtx
		ctx.Constraints = layout.Exact(image.Pt(winW, barH))
		clicked := c.Clicked(ctx)
		hovered := c.Hovered()
		off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		if hovered {
			if close {
				gioFillRect(gtx.Ops, image.Rect(0, 0, winW, barH), gioWindowCloseHover)
			} else {
				gioFillRect(gtx.Ops, image.Rect(0, 0, winW, barH), t.hover)
			}
		}
		iconColor := t.text
		if close && hovered {
			iconColor = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		}
		c.Layout(ctx, func(layout.Context) layout.Dimensions {
			system.ActionInputOp(action).Add(gtx.Ops)
			sz := gtx.Dp(unit.Dp(22))
			st.drawGioIcon(gtx, icon, image.Rect((winW-sz)/2, (barH-sz)/2, (winW+sz)/2, (barH+sz)/2), iconColor, 0, false)
			return layout.Dimensions{Size: image.Pt(winW, barH)}
		})
		off.Pop()
		return clicked
	}
	minClicked := windowButton(&st.windowMinClick, minX, system.ActionMinimize, false, gioIconKindMinimize)
	maxAction := system.ActionMaximize
	maxIcon := gioIconKindMaximize
	if st.maximized {
		maxAction, maxIcon = system.ActionUnmaximize, gioIconKindRestore
	}
	maxClicked := windowButton(&st.windowMaxClick, maxX, maxAction, false, maxIcon)
	closeClicked := windowButton(&st.windowCloseClick, closeX, system.ActionClose, true, gioIconKindClose)
	if minClicked && st.w != nil {
		st.w.Perform(system.ActionMinimize)
	}
	if maxClicked && st.w != nil {
		st.w.Perform(maxAction)
	}
	if closeClicked && st.w != nil {
		st.w.Perform(system.ActionClose)
	}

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

	// Blank parts of the titlebar drag the window. Tabs and buttons are blocked
	// above, so their clicks still reach Gio instead of becoming HTCAPTION.
	if st.settings == nil && !st.menuOpen {
		cursor := 0
		for _, b := range blocked {
			if b.Min.X > cursor {
				gioTitlebarDrag(gtx, image.Rect(cursor, 0, b.Min.X, barH))
			}
			if b.Max.X > cursor {
				cursor = b.Max.X
			}
		}
		if cursor < maxW {
			gioTitlebarDrag(gtx, image.Rect(cursor, 0, maxW, barH))
		}
	}
	return barH
}

// gioTitlebarDrag turns a blank titlebar rectangle into a system move area.
// Windows returns HTCAPTION for it: dragging moves the window and a double
// click maximises/restores it. Callers must keep it clear of clickable chrome.
func gioTitlebarDrag(gtx layout.Context, r image.Rectangle) {
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
}

// gioWindowCloseHover is the Windows-style hover background for the close
// button. It is not a UI theme token: close is conventionally red everywhere.
var gioWindowCloseHover = color.NRGBA{R: 0xc4, G: 0x2b, B: 0x1c, A: 0xff}

func (st *gioState) tabButton(gtx layout.Context, tv tabView, index int, active bool, x, y, w, h int, clickedTab, clickedClose *int, t gioColors, activeBG color.NRGBA) {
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
	// The active tab is a chip in the terminal page's color, not the UI
	// theme's raised color. Re-derive its ink from that background so text,
	// close affordance and accent stay readable on both light and dark pages.
	if active {
		t = gioActiveTabColors(t, activeBG)
		// Top corners only: the bottom edge joins the sampled page color
		// without rounded cut-outs at the junction.
		defer clip.RRect{Rect: image.Rect(0, 0, w, h), NW: radius, NE: radius}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, activeBG)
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

// gioActiveTabBackground returns the active page's actual background color.
// A terminal snapshot is the source of truth: it includes the configured
// theme and program overrides such as OSC 11. Without a live terminal (or
// before the first snapshot) the UI theme remains the fallback.
func (st *gioState) gioActiveTabBackground(t gioColors) color.NRGBA {
	if st.activeTerminal() == nil {
		return t.raised
	}
	if st.snap.Cols > 0 && st.snap.Rows > 0 {
		return gioScreenColor(st.snap.Background)
	}
	if th := st.a.gioTerminalTheme(st.gioLight()); th != nil && th.Background != 0 {
		return gioThemeColor(th.Background)
	}
	return t.raised
}

// gioActiveTabColors adjusts the chrome ink for the sampled page color.
// Text keeps the UI theme's 7:1 target, secondary ink 4.5:1, the accent line
// 4.5:1, and hover lightens dark pages and darkens light ones.
func gioActiveTabColors(t gioColors, bg color.NRGBA) gioColors {
	t.text = gioEnsureContrast(t.text, bg, 7)
	t.muted = gioEnsureContrast(t.muted, bg, 4.5)
	t.faint = gioEnsureContrast(t.faint, bg, 3)
	t.accent = gioEnsureContrast(t.accent, bg, 4.5)
	if gioluminance(bg) < 0.45 {
		t.hover = color.NRGBA{R: 255, G: 255, B: 255, A: 0x1c}
	} else {
		t.hover = color.NRGBA{R: 0, G: 0, B: 0, A: 0x12}
	}
	return t
}
