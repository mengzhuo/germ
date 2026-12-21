package app

// The Gio menu-content editor: visibility checkboxes and move up/down
// controls for every built-in context-menu action.

import (
	"image"
	"slices"

	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/mengzhuo/germ/internal/config"
)

func (st *gioState) drawGioMenuEditor(gtx layout.Context, s *gioSettings, t gioColors, key string, x, y, w, h int) {
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	cfg := st.a.config()
	actions := st.a.menuActions(nil)
	byID := make(map[string]menuAction, len(actions))
	for _, action := range actions {
		byID[action.id] = action
	}
	order := menuEditorOrder(cfg)
	rowH := dp(30)
	box := dp(18)
	for i, id := range order {
		ry := y + i*rowH
		if ry+rowH > y+h {
			break
		}
		text := id
		if action, ok := byID[id]; ok {
			text = action.text
		}
		visible := menuIDVisible(cfg.MenuItems, id)
		index := slices.Index(cfg.MenuItems, id)

		// Visibility square: click toggles membership in cfg.MenuItems.
		visClick := st.settingClick(key + ":vis:" + id)
		vctx := gtx
		vctx.Constraints = layout.Exact(image.Pt(box, box))
		visClicked := visClick.Clicked(vctx)
		visHover := visClick.Hovered()
		voff := op.Offset(image.Pt(x, ry+(rowH-box)/2)).Push(gtx.Ops)
		fill := t.base
		border := t.borderStrong
		if visible {
			fill = t.accent
			border = t.accent
		} else if visHover {
			fill = t.hover
		}
		gioFillRound(gtx.Ops, image.Rect(0, 0, box, box), dp(5), fill)
		gioStrokeRound(gtx.Ops, image.Rect(0, 0, box, box), dp(5), 1, border)
		if visible {
			gioIconCheck(gtx.Ops, image.Rect(1, 1, box-1, box-1), t.onAccent, 1.6)
		}
		visClick.Layout(vctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(box, box)} })
		voff.Pop()
		if visClicked {
			a := st.a
			a.updateConfig(func(c *config.Config) { toggleMenuItem(c, id, !visible) })
		}

		// The action label.
		lc := t.text
		wt := gfont.Normal
		if !visible {
			lc = t.muted
		} else {
			wt = gfont.Medium
		}
		tw := w - dp(28) - dp(58)
		if tw < dp(60) {
			tw = dp(60)
		}
		sz := gioMeasureText(gtx, st.th, 12.5, wt, text, tw, 1)
		gioTextAt(gtx, st.th, text, image.Pt(x+dp(28), ry+(rowH-sz.Y)/2), tw, 12.5, wt, lc, 1)

		// Move up / down.
		upDisabled := !visible || index <= 0
		downDisabled := !visible || index < 0 || index >= len(cfg.MenuItems)-1
		arrow := func(dx int, up, disabled bool, ck string, fn func()) {
			if disabled {
				gioIconChevron(gtx.Ops, image.Rect(x+dx+dp(4), ry+dp(6), x+dx+dp(20), ry+rowH-dp(6)), t.faint, 1.5, up)
				return
			}
			c := st.settingClick(ck)
			cctx := gtx
			cctx.Constraints = layout.Exact(image.Pt(dp(24), dp(24)))
			clicked := c.Clicked(cctx)
			hover := c.Hovered()
			off := op.Offset(image.Pt(x+dx, ry+dp(3))).Push(gtx.Ops)
			if hover {
				gioFillRound(gtx.Ops, image.Rect(0, 0, dp(24), dp(24)), dp(6), t.hover)
			}
			ac := t.muted
			if hover {
				ac = t.text
			}
			gioIconChevron(gtx.Ops, image.Rect(dp(3), dp(4), dp(21), dp(20)), ac, 1.5, up)
			c.Layout(cctx, func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(dp(24), dp(24))} })
			off.Pop()
			if clicked {
				fn()
			}
		}
		arrow(w-dp(54), true, upDisabled, key+":up:"+id, func() {
			st.a.updateConfig(func(c *config.Config) { moveMenuItem(c, id, -1) })
		})
		arrow(w-dp(28), false, downDisabled, key+":down:"+id, func() {
			st.a.updateConfig(func(c *config.Config) { moveMenuItem(c, id, 1) })
		})
	}
}
