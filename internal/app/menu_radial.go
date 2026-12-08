package app

import (
	"math"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	radialFocusOutside = -2
	radialFocusClose   = -1
)

type radialMenuState struct {
	app           *App
	actions       []menuAction
	layout        radialLayout
	offsets       *core.Signal[[]radialPoint]
	active        *core.Signal[int]
	stopAnimation func()
}

func (s *radialMenuState) currentOffsets() []radialPoint {
	return append([]radialPoint(nil), s.offsets.GetUntracked()...)
}

func (s *radialMenuState) order() []int {
	active := s.active.GetUntracked()
	order := make([]int, len(s.actions))
	for i := range order {
		order[i] = i
	}
	if active >= 0 && active < len(order) {
		order = append(order[:active], order[active+1:]...)
		order = append(order, active)
	}
	return order
}

func (s *radialMenuState) close() {
	s.stopAnimation()
	s.app.setMenuOpen(false)
}

func (s *radialMenuState) activate(index int) {
	s.stopAnimation()
	if index == radialFocusClose {
		s.app.setMenuOpen(false)
		return
	}
	if index < 0 || index >= len(s.actions) {
		return
	}
	action := s.actions[index]
	if action.disabled != nil && action.disabled() {
		return
	}
	s.app.setMenuOpen(false)
	action.run()
}

func (s *radialMenuState) hover(point core.Point) {
	hit := hitRadial(s.layout, s.currentOffsets(), s.order(), radialFromCore(point))
	active := radialFocusOutside
	if hit.Close {
		active = radialFocusClose
	} else if hit.Action >= 0 {
		active = hit.Action
	}
	if active != s.active.GetUntracked() {
		s.active.Set(active)
	}
}

func (s *radialMenuState) press(point core.Point) {
	s.stopAnimation()
	hit := hitRadial(s.layout, s.currentOffsets(), s.order(), radialFromCore(point))
	switch {
	case hit.Close:
		s.app.setMenuOpen(false)
	case hit.Outside:
		s.app.setMenuOpen(false)
	case hit.Action >= 0:
		s.activate(hit.Action)
	}
}

func (s *radialMenuState) key(event core.KeyEvent) bool {
	s.stopAnimation()
	active := s.active.GetUntracked()
	count := len(s.actions)
	switch event.Key {
	case "escape":
		s.close()
	case "down", "right":
		if active < 0 {
			active = 0
		} else {
			active = (active + 1) % count
		}
		s.active.Set(active)
	case "up", "left":
		if active < 0 {
			active = count - 1
		} else {
			active = (active - 1 + count) % count
		}
		s.active.Set(active)
	case "tab":
		if event.Modifiers.Shift {
			if active == radialFocusClose {
				active = count - 1
			} else if active == 0 {
				active = radialFocusClose
			} else if active > 0 {
				active--
			}
		} else {
			if active == radialFocusClose || active == radialFocusOutside {
				active = 0
			} else if active == count-1 {
				active = radialFocusClose
			} else {
				active++
			}
		}
		s.active.Set(active)
	case "enter", "space":
		s.activate(active)
	default:
		return false
	}
	return true
}

func radialPath(polygon []radialPoint) core.Path {
	var path core.Path
	if len(polygon) == 0 {
		return path
	}
	path.MoveTo(float32(polygon[0].X), float32(polygon[0].Y))
	for _, p := range polygon[1:] {
		path.LineTo(float32(p.X), float32(p.Y))
	}
	path.ClosePath()
	return path
}

func (s *radialMenuState) draw(cx *core.Scope) func(*core.Drawing, core.Size) {
	return func(d *core.Drawing, size core.Size) {
		palette := ui.ColorsOf(cx).Now()
		offsets := s.offsets.Get()
		active := s.active.Get()
		pressed := core.MouseButtonHeld(cx, core.MouseButtonLeft)
		font := core.Font{Size: core.Points(s.layout.TextSize)}
		for _, index := range s.order() {
			action, sector := s.actions[index], s.layout.Sectors[index]
			polygon := translatedRadialPolygon(sector.Polygon, offsets[index])
			fill := palette.Surface
			if index == active {
				fill = palette.Hover.Over(fill)
			}
			if index == active && pressed {
				fill = palette.Pressed.Over(palette.Surface)
			}
			path := radialPath(polygon)
			if len(s.actions) == 1 && s.layout.FullCircle {
				path.Ellipse(float32(radialDisplayCenter(s.layout, offsets).X), float32(radialDisplayCenter(s.layout, offsets).Y), float32(s.layout.InnerRadius), float32(s.layout.InnerRadius))
				d.SetFillColor(fill)
				d.FillPath(&path, core.EvenOdd)
			} else {
				d.SetFillColor(fill)
				d.FillPath(&path, core.NonZero)
			}
			d.SetStrokeColor(palette.Border)
			d.SetLineWidth(1)
			d.StrokePath(&path)

			content := sector.Content.add(offsets[index])
			color := palette.Text
			disabled := action.disabled != nil && action.disabled()
			if disabled {
				color = ui.Alpha(palette.Text, 0.45)
			}
			d.SetFillColor(color)
			iconSize := float32(s.layout.IconSize)
			d.DrawSVGIn(action.icon(), float32(content.X-s.layout.IconSize/2), float32(content.Y-s.layout.IconTop), iconSize, iconSize)
			label := fitRadialText(action.text, sector.TextWidth, func(text string) float64 { return float64(d.MeasureText(text, font)) })
			if label != "" {
				metrics := d.TextMetrics(label, font)
				d.FillText(label, float32(content.X-float64(metrics.Width)/2), float32(content.Y+s.layout.TextBaseline), font)
			}
			d.Node(core.CanvasNode{
				ID: action.id, Bounds: radialPolygonBounds(polygon), Role: core.RoleMenuItem,
				Label: action.text, Hint: action.shortcut, TestID: "germ-menu-" + action.id,
				Selected: index == active, Disabled: disabled,
			})
		}

		center := radialDisplayCenter(s.layout, offsets)
		d.SetFillColor(palette.Raised)
		if active == radialFocusClose {
			d.SetFillColor(palette.Hover.Over(palette.Raised))
		}
		d.BeginPath()
		d.Ellipse(float32(center.X), float32(center.Y), float32(s.layout.CloseRadius), float32(s.layout.CloseRadius))
		d.Fill()
		d.SetStrokeColor(palette.Border)
		d.Stroke()
		d.SetFillColor(palette.Text)
		closeIconSize := float32(s.layout.CloseIconSize)
		d.DrawSVGIn(lucide.X(), float32(center.X-s.layout.CloseIconSize/2), float32(center.Y-s.layout.CloseIconSize/2), closeIconSize, closeIconSize)
		d.Node(core.CanvasNode{
			ID: "close", Role: core.RoleButton, Label: s.app.messages().CloseMenu, Hint: "Esc",
			TestID: "germ-menu-close", Selected: active == radialFocusClose,
			Bounds: radialRect(center.X-s.layout.CloseRadius, center.Y-s.layout.CloseRadius, 2*s.layout.CloseRadius, 2*s.layout.CloseRadius),
		})
	}
}

func radialFontSize(tb *tab, configured float64) float64 {
	if tb != nil && tb.ref != nil {
		size := float64(tb.ref.FontSize())
		if size > 0 && !math.IsNaN(size) && !math.IsInf(size, 0) {
			return size
		}
	}
	return configured
}

func (a *App) radialOverlay(cx *core.Scope, tb *tab, origin core.Point) core.Node {
	cfg := a.config()
	actions := configuredMenuActions(a.menuActions(tb), cfg.MenuItems)
	layout := newRadialLayoutWithMetrics(origin, len(actions), cfg.RadialSize, radialFontSize(tb, cfg.Font.Size), cfg.RadialPadding)
	state := &radialMenuState{app: a, actions: actions, layout: layout, stopAnimation: func() {}}
	state.offsets = core.NewSignalFunc(cx, make([]radialPoint, len(actions)), nil)
	state.active = core.NewSignal(cx, radialFocusClose)
	motion := newRadialMotion(cx, state.offsets, layout)
	motion.target = &state.layout
	state.stopAnimation = motion.Stop
	canvasRef, inputRef := &core.Ref{}, &core.Ref{}
	focused := false
	cx.Cleanup(func() { state.stopAnimation() })
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	canvas := core.Canvas{
		Ref: canvasRef, TestID: "germ-menu-canvas", Style: fill, Draw: state.draw(cx),
		OnLayout: func(bounds core.Bounds) { motion.Resize(bounds.Size) },
		OnPress:  func(event core.PressEvent) { state.press(event.Position) },
		OnAccessibilityAction: func(event core.CanvasActionEvent) {
			if event.Action != core.ActionActivate {
				return
			}
			if event.NodeID == "close" || event.NodeID == "germ-menu-close" {
				state.activate(radialFocusClose)
				return
			}
			for i, action := range state.actions {
				if event.NodeID == action.id || event.NodeID == "germ-menu-"+action.id {
					state.activate(i)
					return
				}
			}
		},
	}
	return core.Overlay{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Role: core.RoleMenu, Label: a.messages().Settings.Title, TestID: "germ-menu-radial",
		OnCancel: state.close, OnPressOutside: func(core.Point) { state.close() },
		Children: []core.Node{core.View{
			Ref: inputRef, TestID: "germ-menu-input", Style: fill, Focusable: func() bool { return true },
			OnLayout: func(core.Bounds) {
				if !focused {
					focused = true
					inputRef.Focus()
				}
			},
			OnMouseMove:  func(event core.MouseEvent) { state.hover(event.Position) },
			OnMouseLeave: func(core.MouseEvent) { state.active.Set(radialFocusOutside) },
			OnKeyDown:    state.key,
			Children:     []core.Node{canvas},
		}},
	}
}

// openMenuAt asks for the radial menu on a secondary click, unless a program
// that captured the mouse owns it.
func (a *App) openMenuAt(tb *tab, event core.ContextMenuEvent) {
	a.setMenuModifiers(event.Modifiers)
	if !a.menuAllowed(tb, event.Modifiers) {
		return
	}
	a.setMenuOrigin(event.PagePosition)
	a.setMenuOpen(true)
}

func (a *App) radialMenu(tb *tab, view terminal.View) core.Node {
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	// A program that captured the mouse gets the right click, but Shift asks
	// for the app's menu: the view reports it here, where menuAllowed decides.
	view.ContextMenu = func(event core.ContextMenuEvent) { a.openMenuAt(tb, event) }
	trigger := core.View{
		Style: fill, Children: []core.Node{view},
		OnContextMenu: func(event core.ContextMenuEvent) { a.openMenuAt(tb, event) },
	}
	return core.View{Style: fill, Children: []core.Node{
		trigger,
		core.Show{When: a.menuIsOpen, Then: func(cx *core.Scope) core.Node {
			return a.radialOverlay(cx, tb, a.currentMenuOrigin())
		}},
	}}
}
