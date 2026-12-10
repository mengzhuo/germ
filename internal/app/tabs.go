package app

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const tabBarHeight core.Points = 40

// configureTitleBar gives the window's title-bar row to the tab strip.
func configureTitleBar(cx *core.Scope) core.Node {
	if desktop.IsAvailable(cx) {
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, tabBarHeight)
		desktop.SetWindowBorderColor(cx, cx.Palette().Background)
	}
	return nil
}

// tabStrip draws Chrome-like session tabs in the title bar. Its background
// drags the window; every interactive child explicitly opts out of dragging.
func (a *App) tabStrip(cx *core.Scope) core.Node {
	a.rev.Get()
	tabs, active := a.snapshot()
	children := make([]core.Node, 0, len(tabs)+3)
	for i, tb := range tabs {
		children = append(children, a.tabButton(cx, tb, i, i == active))
	}
	children = append(children,
		ui.IconButton{Icon: lucide.Plus, OnPress: a.Open, Label: a.messages().NewTab, TestID: "new-tab"},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}},
		ui.IconButton{Icon: lucide.Settings, Label: a.messages().Settings.Title, OnPress: a.OpenSettings, TestID: "open-settings"},
	)
	return core.View{
		TestID:  "tab-strip",
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4,
			FlexShrink: core.NoShrink,
		},
		StyleFunc: func() core.Style {
			bar, safe := desktop.TitleBar(cx), core.Insets(cx)
			return core.Style{
				Height: core.Pt(max(tabBarHeight, bar.Top) + safe.Top),
				Padding: core.Edges{
					Top: safe.Top, Left: 8 + bar.Left + safe.Left,
					Right: 8 + bar.Right + safe.Right,
				},
				Background: ui.Chrome(cx),
			}
		},
		Children: children,
	}
}

// tabButton returns one tab's activation and close controls as siblings.
// The outer face owns the shared hover state; neither button nests in the other.
func (a *App) tabButton(cx *core.Scope, tb tabView, index int, active bool) core.Node {
	colors := ui.ColorsOf(cx)
	face := func() core.Style {
		palette := cx.Palette()
		style := core.Style{
			Hover:  &core.Style{Background: palette.SurfaceHover},
			Active: &core.Style{Background: palette.SurfacePressed},
		}
		if active {
			style.Background = palette.Background
		}
		return style
	}
	textColor := colors.Muted
	if active {
		textColor = colors.Text
	}
	return core.View{
		TestID: fmt.Sprintf("tab-face-%d", index),
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter,
			Height: core.Pt(32), MinWidth: core.Pt(68), MaxWidth: core.Pt(220),
			FlexShrink: core.Shrink(1), Group: "germ-tab", CornerRadius: 7,
			BorderCurve: core.BorderCurveContinuous,
		},
		StyleFunc: face,
		Children: []core.Node{
			base.Button{
				OnPress:  func(core.PressEvent) { a.Activate(index) },
				Selected: func() bool { return active },
				Label:    tb.fullLabel(index), TestID: fmt.Sprintf("tab-%d", index),
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
				Style: core.Style{
					FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
					Height: core.Pt(32), Padding: core.Edges{Left: 12, Right: 4},
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				},
				StyleFunc: func() core.Style {
					return core.Style{Color: textColor(), FocusVisible: ui.FocusRing(cx, -2)}
				},
				Children: []core.Node{core.Text{
					Content: tb.label(index), TestID: fmt.Sprintf("tab-label-%d", index),
					MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
					Style: core.Style{
						FontSize: 12, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
						WhiteSpace: core.WhiteSpaceNoWrap, TextOverflow: core.EllipsizeTail,
					},
				}},
			},
			base.Button{
				OnPress: func(core.PressEvent) { _ = a.closeAt(index) },
				Label:   a.messages().CloseTab, TestID: fmt.Sprintf("tab-close-%d", index),
				Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
				Style: core.Style{
					Width: core.Pt(24), Height: core.Pt(24), FlexShrink: core.NoShrink,
					Margin: core.Edges{Right: 4}, AlignItems: core.AlignCenter,
					JustifyContent: core.JustifyCenter, CornerRadius: 6,
				},
				StyleFunc: func() core.Style {
					return core.Style{
						Color:        colors.Muted(),
						GroupStyle:   &core.GroupStyle{Hover: &core.Style{Color: colors.Text()}},
						Hover:        &core.Style{Background: ui.Alpha(colors.Text(), 0.12), Color: colors.Text()},
						Active:       &core.Style{Background: ui.Alpha(colors.Text(), 0.18)},
						FocusVisible: ui.FocusRing(cx, -2),
					}
				},
				Children: []core.Node{ui.Icon(lucide.X, 12, colors.Muted)},
			},
		},
	}
}

// closeAt closes exactly index and preserves the active session when an
// earlier inactive tab disappears. Closing the active tab selects its neighbour.
func (a *App) closeAt(index int) error {
	a.mu.Lock()
	if index < 0 || index >= len(a.tabs) {
		a.mu.Unlock()
		return fmt.Errorf("no session %d", index)
	}
	tb := a.tabs[index]
	copy(a.tabs[index:], a.tabs[index+1:])
	a.tabs[len(a.tabs)-1] = nil
	a.tabs = a.tabs[:len(a.tabs)-1]
	switch {
	case len(a.tabs) == 0:
		a.active = -1
	case index < a.active:
		a.active--
	case index == a.active && a.active >= len(a.tabs):
		a.active = len(a.tabs) - 1
	}
	a.mu.Unlock()

	a.setMenuOpen(false)
	err := tb.term.Close()
	a.notify()
	return err
}
