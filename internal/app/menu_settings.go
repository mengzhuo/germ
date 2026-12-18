package app

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
)

func menuIDVisible(items []string, id string) bool {
	for _, candidate := range items {
		if candidate == id {
			return true
		}
	}
	return false
}

// menuEditorOrder lists visible actions in configured order, then every hidden built-in action.
func menuEditorOrder(cfg config.Config) []string {
	out := append([]string(nil), cfg.MenuItems...)
	for _, id := range config.AllMenuItems() {
		if !menuIDVisible(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func toggleMenuItem(cfg *config.Config, id string, visible bool) {
	if visible {
		if !menuIDVisible(cfg.MenuItems, id) {
			cfg.MenuItems = append(cfg.MenuItems, id)
		}
		return
	}
	if len(cfg.MenuItems) <= 1 {
		return
	}
	out := cfg.MenuItems[:0]
	for _, candidate := range cfg.MenuItems {
		if candidate != id {
			out = append(out, candidate)
		}
	}
	cfg.MenuItems = append([]string(nil), out...)
}

func moveMenuItem(cfg *config.Config, id string, delta int) {
	if !menuIDVisible(cfg.MenuItems, id) {
		return
	}
	index := -1
	for i, candidate := range cfg.MenuItems {
		if candidate == id {
			index = i
			break
		}
	}
	next := index + delta
	if index < 0 || next < 0 || next >= len(cfg.MenuItems) {
		return
	}
	cfg.MenuItems[index], cfg.MenuItems[next] = cfg.MenuItems[next], cfg.MenuItems[index]
	cfg.MenuItems = append([]string(nil), cfg.MenuItems...)
}

func (a *App) menuSettingsItems(m messages.SettingsText) []ui.SettingsItem {
	keywords := []string{"菜单", "圆形", "圆盘", "大小", "内边距", "间距", "排序", "menu", "radial", "size", "padding"}
	return []ui.SettingsItem{
		{
			ID: "menu-style", Title: m.MenuStyle, Keywords: keywords,
			Control: ui.Select[string]{
				Options:  []ui.Option[string]{{Value: "list", Label: m.MenuStyleList}, {Value: "radial", Label: m.MenuStyleRadial}},
				Value:    func() string { return a.configLive().MenuStyle },
				OnChange: func(value string) { a.updateConfig(func(c *config.Config) { c.MenuStyle = value }) },
				Label:    m.MenuStyle, TestID: "set-menu-style",
			},
		},
		{
			ID: "radial-size", Title: m.RadialSize, Description: m.RadialSizeNote, Keywords: keywords,
			Control: ui.NumberInput{
				Value:    func() float64 { return a.configLive().RadialSize },
				OnChange: func(value float64) { a.updateConfig(func(c *config.Config) { c.RadialSize = value }) },
				Min:      config.RadialSizeMin, Max: config.RadialSizeMax, Step: 20, NoSnap: true,
				Disabled: func() bool { return a.configLive().MenuStyle != config.MenuStyleRadial },
				Label:    m.RadialSize, TestID: "set-radial-size",
			},
		},
		{
			ID: "radial-padding", Title: m.RadialPadding, Description: m.RadialPaddingNote, Keywords: keywords,
			Control: ui.NumberInput{
				Value:    func() float64 { return a.configLive().RadialPadding },
				OnChange: func(value float64) { a.updateConfig(func(c *config.Config) { c.RadialPadding = value }) },
				Min:      config.RadialPaddingMin, Max: config.RadialPaddingMax, Step: 1, NoSnap: true,
				Disabled: func() bool { return a.configLive().MenuStyle != config.MenuStyleRadial },
				Label:    m.RadialPadding, TestID: "set-radial-padding",
			},
		},
		{
			ID: "menu-content", Title: m.MenuContent, Description: m.MenuContentNote,
			Keywords: keywords, Stacked: true, Control: a.menuSettingsEditor(m),
		},
		{
			ID: "menu-reset", Title: m.MenuRestoreDefaults, Keywords: keywords,
			Control: ui.Button{Text: m.MenuRestoreDefaults, TestID: "menu-reset", OnPress: func() {
				a.updateConfig(func(c *config.Config) { c.MenuItems = config.DefaultMenuItems() })
			}},
		},
	}
}

func (a *App) menuSettingsEditor(m messages.SettingsText) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		cfg := a.configLive()
		actions := a.menuActions(nil)
		byID := make(map[string]menuAction, len(actions))
		for _, action := range actions {
			byID[action.id] = action
		}
		rows := make([]core.Node, 0, len(config.AllMenuItems()))
		visibleIndex := 0
		for _, id := range menuEditorOrder(cfg) {
			action := byID[id]
			visible := menuIDVisible(cfg.MenuItems, id)
			index := visibleIndex
			if visible {
				visibleIndex++
			}
			rows = append(rows, core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					ui.Checkbox{
						Checked: func() bool { return menuIDVisible(a.configLive().MenuItems, id) },
						Disabled: func() bool {
							current := a.configLive().MenuItems
							return menuIDVisible(current, id) && len(current) == 1
						},
						OnChange: func(checked bool) {
							a.updateConfig(func(c *config.Config) { toggleMenuItem(c, id, checked) })
						},
						Text: action.text, Label: action.text, TestID: "menu-item-" + id,
						Style: core.Style{FlexGrow: 1},
					},
					ui.Button{
						Icon: lucide.ChevronUp, Label: m.MoveUp + " " + action.text, TestID: "menu-up-" + id,
						Disabled: func() bool { return !visible || index == 0 },
						OnPress:  func() { a.updateConfig(func(c *config.Config) { moveMenuItem(c, id, -1) }) },
					},
					ui.Button{
						Icon: lucide.ChevronDown, Label: m.MoveDown + " " + action.text, TestID: "menu-down-" + id,
						Disabled: func() bool { return !visible || index == len(cfg.MenuItems)-1 },
						OnPress:  func() { a.updateConfig(func(c *config.Config) { moveMenuItem(c, id, 1) }) },
					},
				},
			})
		}
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: rows}
	})
}
