package app

import (
	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
	ui "github.com/mengzhuo/germ/internal/settingsui"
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
			Keywords: keywords, Stacked: true,
		},
		{
			ID: "menu-reset", Title: m.MenuRestoreDefaults, Keywords: keywords,
			Control: ui.Button{Text: m.MenuRestoreDefaults, TestID: "menu-reset", OnPress: func() {
				a.updateConfig(func(c *config.Config) { c.MenuItems = config.DefaultMenuItems() })
			}},
		},
	}
}
