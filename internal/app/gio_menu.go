package app

// The Gio list context menu: theme-derived surface, grouped rows, keycap
// shortcuts and keyboard navigation (Up/Down/Enter/Escape).

import (
	"image"
	"image/color"

	gfont "gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func (st *gioState) menuDisabled(i int) bool {
	if i < 0 || i >= len(st.menuActions) {
		return true
	}
	act := st.menuActions[i]
	disabled := act.disabled != nil && act.disabled()
	if t := st.activeTerminal(); t != nil {
		switch act.id {
		case "copy":
			disabled = t.SelectedText() == ""
		case "paste", "select-all", "clear":
			disabled = false
		}
	}
	return disabled
}

func (st *gioState) moveGioMenu(dir int) {
	n := len(st.menuActions)
	if !st.menuOpen || n == 0 {
		return
	}
	i := st.menuSel
	for k := 0; k < n; k++ {
		i = (i + dir + n) % n
		if !st.menuDisabled(i) {
			st.menuSel = i
			return
		}
	}
}

func (st *gioState) chooseGioMenuSelection(gtx layout.Context) {
	if st.menuSel >= 0 && st.menuSel < len(st.menuActions) && !st.menuDisabled(st.menuSel) {
		st.activateGioMenu(st.menuSel, gtx)
	}
}

func (st *gioState) activateGioMenu(i int, gtx layout.Context) {
	if i < 0 || i >= len(st.menuActions) {
		return
	}
	act := st.menuActions[i]
	st.menuOpen = false
	st.menuRadial = false
	st.menuSel = -1
	st.menuActions = nil
	st.menuClicks = nil
	term := st.activeTerminal()
	switch act.id {
	case "settings":
		st.openGioSettings()
	case "copy":
		st.copyGioSelection(gtx)
	case "paste":
		gtx.Execute(clipboard.ReadCmd{Tag: &st.clipboardTag})
	case "select-all":
		if term != nil {
			term.SelectAllText()
		}
	case "clear":
		if term != nil {
			term.ClearScreen()
		}
	default:
		act.run()
	}
}

// drawMenu paints the configured Gio context menu (radial or list).
func (st *gioState) drawMenu(gtx layout.Context) {
	if !st.menuOpen || len(st.menuActions) == 0 {
		return
	}
	if st.menuRadial {
		st.drawGioRadialMenu(gtx)
		return
	}
	t := st.gioColorsFor()
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	mpad := dp(6)
	rowH := dp(32)
	sepH := dp(9)
	rowPadX := dp(10)
	maxText, maxShortcut := 0, 0
	shortcuts := make([]string, len(st.menuActions))
	for i, act := range st.menuActions {
		shortcuts[i] = gioShortcutText(act.shortcut)
		tw := gioMeasureText(gtx, st.th, 13, gfont.Normal, act.text, 1<<20, 1).X
		if tw > maxText {
			maxText = tw
		}
		if shortcuts[i] != "" {
			sw := gioMeasureText(gtx, st.th, 10.5, gfont.Normal, shortcuts[i], 1<<20, 1).X + dp(12)
			if sw > maxShortcut {
				maxShortcut = sw
			}
		}
	}
	w := 2*mpad + 2*rowPadX + maxText + dp(24) + maxShortcut
	if w < dp(224) {
		w = dp(224)
	}
	if w > dp(360) {
		w = dp(360)
	}
	h := 2 * mpad
	for i := range st.menuActions {
		if i > 0 && st.menuActions[i-1].group != st.menuActions[i].group {
			h += sepH
		}
		h += rowH
	}
	x, y := st.menuX, st.menuY
	mx, my := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	if x+w > mx-4 {
		x = mx - w - 4
	}
	if y+h > my-4 {
		y = my - h - 4
	}
	if x < 4 {
		x = 4
	}
	if y < 4 {
		y = 4
	}
	st.menuRect = image.Rect(x, y, x+w, y+h)

	// Soft halo, filled panel, hairline border.
	for i := 3; i >= 1; i-- {
		gioFillRound(gtx.Ops, gioExpand(st.menuRect, i*dp(2)), dp(10)+i*dp(2), color.NRGBA{A: 26})
	}
	gioFillRound(gtx.Ops, st.menuRect, dp(10), t.overlay)
	gioStrokeRound(gtx.Ops, st.menuRect, dp(10), 1, t.borderStrong)

	chosen := -1
	rowY := y + mpad
	for i := range st.menuActions {
		act := st.menuActions[i]
		if i > 0 && st.menuActions[i-1].group != act.group {
			gioFillRect(gtx.Ops, image.Rect(x+dp(12), rowY+sepH/2, x+w-dp(12), rowY+sepH/2+1), t.border)
			rowY += sepH
		}
		row := image.Rect(x+mpad, rowY, x+w-mpad, rowY+rowH)
		rowW := row.Dx()
		disabled := st.menuDisabled(i)
		cctx := gtx
		cctx.Constraints = layout.Exact(row.Size())
		c := &st.menuClicks[i]
		clicked := c.Clicked(cctx)
		hover := c.Hovered()
		selected := st.menuSel == i
		off := op.Offset(row.Min).Push(gtx.Ops)
		if !disabled && (hover || selected) {
			gioFillRound(gtx.Ops, image.Rect(0, 0, rowW, rowH), dp(6), t.accentSoft)
		}
		lc := t.text
		if disabled {
			lc = t.faint
		} else if selected {
			lc = t.accent
		}
		shortcutW := 0
		if shortcuts[i] != "" {
			shortcutW = gioMeasureText(gtx, st.th, 10.5, gfont.Normal, shortcuts[i], 1<<20, 1).X + dp(12)
		}
		textMax := rowW - 2*rowPadX - shortcutW - dp(10)
		if textMax < dp(40) {
			textMax = dp(40)
		}
		sz := gioMeasureText(gtx, st.th, 13, gfont.Normal, act.text, textMax, 1)
		gioTextAt(gtx, st.th, act.text, image.Pt(rowPadX, (rowH-sz.Y)/2), textMax, 13, gfont.Normal, lc, 1)
		if shortcuts[i] != "" {
			kh := rowH - dp(12)
			kx := rowW - rowPadX - shortcutW
			gioKeycap(gtx, st.th, t, shortcuts[i], image.Pt(kx, (rowH-kh)/2), kh)
		}
		c.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: row.Size()} })
		off.Pop()
		if clicked && !disabled {
			chosen = i
		}
		rowY += rowH
	}
	if chosen >= 0 {
		st.activateGioMenu(chosen, gtx)
	}
}
