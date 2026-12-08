package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// menuAction is one built-in operation shared by both menu styles.
type menuAction struct {
	id       string
	group    string
	text     string
	icon     func() *core.SVG
	shortcut string
	run      func()
	disabled func() bool
}

// menuActions builds current-language actions bound to the active tab.
func (a *App) menuActions(tb *tab) []menuAction {
	m := a.messages()
	var ref *terminal.Ref
	if tb != nil {
		ref = tb.ref
	}
	perform := func(action terminal.Action, amount core.Points) func() {
		return func() {
			if ref != nil {
				ref.Perform(action, amount)
			}
		}
	}
	hasRef := func() bool { return ref != nil }
	noSelection := func() bool { return ref == nil || !ref.Selected() }
	return []menuAction{
		{id: "new-tab", group: "tabs", text: m.NewTab, icon: lucide.Plus, shortcut: "ctrl+shift+t", run: a.Open},
		{id: "close-tab", group: "tabs", text: m.CloseTab, icon: lucide.X, shortcut: "ctrl+shift+w", run: a.CloseActive},
		{id: "copy", group: "edit", text: m.Copy, icon: lucide.Copy, shortcut: "ctrl+shift+c", run: func() {
			if ref != nil {
				ref.Copy()
			}
		}, disabled: noSelection},
		{id: "paste", group: "edit", text: m.Paste, icon: lucide.ClipboardPaste, shortcut: "ctrl+shift+v", run: func() {
			if ref != nil {
				ref.Paste()
			}
		}, disabled: func() bool { return !hasRef() }},
		{id: "select-all", group: "edit", text: m.SelectAll, icon: lucide.LassoSelect, run: func() {
			if ref != nil {
				ref.SelectAll()
			}
		}, disabled: func() bool { return !hasRef() }},
		{id: "clear", group: "edit", text: m.ClearScreen, icon: lucide.Eraser, run: perform(terminal.ClearScreen, 0)},
		{id: "zoom-in", group: "view", text: m.ZoomIn, icon: lucide.ZoomIn, shortcut: "ctrl+=", run: perform(terminal.IncreaseFontSize, 1)},
		{id: "zoom-out", group: "view", text: m.ZoomOut, icon: lucide.ZoomOut, shortcut: "ctrl+-", run: perform(terminal.DecreaseFontSize, 1)},
		{id: "zoom-reset", group: "view", text: m.ResetZoom, icon: lucide.RotateCcw, shortcut: "ctrl+0", run: perform(terminal.ResetFontSize, 0)},
		{id: "settings", group: "settings", text: m.Settings.Title, icon: lucide.Settings, shortcut: "ctrl+,", run: a.OpenSettings},
	}
}

// configuredMenuActions applies the already normalized order and visibility.
func configuredMenuActions(all []menuAction, ids []string) []menuAction {
	byID := make(map[string]menuAction, len(all))
	for _, action := range all {
		byID[action.id] = action
	}
	out := make([]menuAction, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		action, ok := byID[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, action)
	}
	return out
}

// listMenuChildren inserts separators only between adjacent visible groups.
func listMenuChildren(actions []menuAction) []core.Node {
	children := make([]core.Node, 0, len(actions)*2)
	for i, action := range actions {
		if i > 0 && actions[i-1].group != action.group {
			children = append(children, ui.MenuSeparator{})
		}
		children = append(children, ui.MenuItem{
			Text: action.text, Icon: action.icon, Shortcut: action.shortcut,
			OnSelect: action.run, Disabled: action.disabled,
			TestID: "germ-menu-" + action.id,
		})
	}
	return children
}

// menu keeps one open state while selecting the configured presentation.
func (a *App) menu(tb *tab, view terminal.View) core.Node {
	if a.config().MenuStyle == "radial" {
		return a.radialMenu(tb, view)
	}
	return a.listMenu(tb, view)
}

// listMenu is the original styled list, fed by the configured action order.
func (a *App) listMenu(tb *tab, view terminal.View) core.Node {
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	// A program that captured the mouse gets the right click, but Shift asks
	// for the menu: the view reports it here, where menuAllowed decides.
	view.ContextMenu = func(event core.ContextMenuEvent) { a.openMenuAt(tb, event) }
	return ui.ContextMenu{
		Open: a.menuIsOpen,
		OnOpenChange: func(open bool, _ base.Reason) {
			// The list's trigger sees no modifiers: a program that captures the
			// mouse keeps the secondary click unless Shift asks for the menu,
			// which the view reports through ContextMenu.
			if open && a.mouseCaptured(tb) {
				return
			}
			a.setMenuOpen(open)
		},
		Style:    fill,
		Trigger:  core.View{Style: fill, Children: []core.Node{view}},
		Children: listMenuChildren(configuredMenuActions(a.menuActions(tb), a.config().MenuItems)),
	}
}
