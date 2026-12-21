package app

// The context menu's action registry. Both the Gio list menu and
// menu settings read the same ordered actions.

import (
	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/terminal"
)

// menuAction is one built-in operation.
type menuAction struct {
	id       string
	group    string
	text     string
	shortcut string
	run      func()
	disabled func() bool
}

// menuActions builds current-language actions bound to the active tab.
func (a *App) menuActions(tb *tab) []menuAction {
	m := a.messages()
	var term *terminal.Terminal
	if tb != nil {
		term, _ = tb.term.(*terminal.Terminal)
	}
	cmd := func(action func(*terminal.Terminal)) func() {
		return func() {
			if term != nil {
				action(term)
			}
		}
	}
	noSelection := func() bool {
		return term == nil || term.SelectedText() == ""
	}
	return []menuAction{
		{id: "new-tab", group: "tabs", text: m.NewTab, shortcut: "ctrl+shift+t", run: a.Open},
		{id: "close-tab", group: "tabs", text: m.CloseTab, shortcut: "ctrl+shift+w", run: a.CloseActive},
		{id: "copy", group: "edit", text: m.Copy, shortcut: "ctrl+shift+c", disabled: noSelection},
		{id: "paste", group: "edit", text: m.Paste, shortcut: "ctrl+shift+v"},
		{id: "select-all", group: "edit", text: m.SelectAll, run: cmd(func(t *terminal.Terminal) { t.SelectAllText() })},
		{id: "clear", group: "edit", text: m.ClearScreen, run: cmd(func(t *terminal.Terminal) { t.ClearScreen() })},
		{id: "zoom-in", group: "view", text: m.ZoomIn, shortcut: "ctrl+=", run: func() { a.zoomActive(1) }},
		{id: "zoom-out", group: "view", text: m.ZoomOut, shortcut: "ctrl+-", run: func() { a.zoomActive(-1) }},
		{id: "zoom-reset", group: "view", text: m.ResetZoom, shortcut: "ctrl+0", run: func() { a.zoomActive(0) }},
		{id: "settings", group: "settings", text: m.Settings.Title, shortcut: "ctrl+,"},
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

// zoomActive changes the terminal font size from the menu. The Gio dialog
// and the terminal renderer both read cfg.Font.Size; 6..72 is the usable range.
func (a *App) zoomActive(delta int) {
	a.updateConfig(func(c *config.Config) {
		if delta == 0 {
			c.Font.Size = config.Default().Font.Size
			return
		}
		c.Font.Size += float64(delta)
		if c.Font.Size < 6 {
			c.Font.Size = 6
		}
		if c.Font.Size > 72 {
			c.Font.Size = 72
		}
	})
}
