package app

// Scroll routing for modal surfaces. Gio dispatch gives a hit-test node's
// pointer filter priority over nodes behind it, so a full-window clickable
// scrim would swallow the wheel. A pass-through scroll catcher over the
// modal content gets the wheel first without blocking the dialog's clicks.

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// gioScrollCatcher registers a pass-through wheel handler over r.
func (st *gioState) gioScrollCatcher(gtx layout.Context, r image.Rectangle) {
	if r.Empty() {
		return
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect(r).Push(gtx.Ops)
	event.Op(gtx.Ops, &st.scrollTag)
	area.Pop()
	pass.Pop()
}

// applyGioWheel moves the settings page or the picker list by one wheel step.
func (st *gioState) applyGioWheel(gtx layout.Context, dy float32) {
	s := st.settings
	if s == nil {
		return
	}
	n := int(dy)
	if n == 0 && dy != 0 {
		n = 1
		if dy < 0 {
			n = -1
		}
	}
	if p := s.picker; p != nil {
		if p.searchable {
			p.scroll -= n * gtx.Dp(unit.Dp(34))
		}
		return
	}
	s.scroll -= n * gtx.Dp(unit.Dp(48))
}
