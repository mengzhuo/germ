package app

import (
	"fmt"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
	"github.com/mengzhuo/germ/internal/settingsui"
	"github.com/mengzhuo/germ/internal/terminal"
)

// standardANSIPalette is Windows Terminal's Campbell palette, in ANSI order.
var standardANSIPalette = [...]string{
	"#0c0c0c", "#c50f1f", "#13a10e", "#c19c00",
	"#0037da", "#881798", "#3a96dd", "#cccccc",
	"#767676", "#e74856", "#16c60c", "#f9f1a5",
	"#3b78ff", "#b4009e", "#61d6d6", "#ffffff",
}

// effectivePalette resolves one appearance without retaining its theme or configuration slices.
func (a *App) effectivePalette(dark bool) [16]settingsui.Color {
	a.mu.Lock()
	theme, override := a.lightTheme, a.cfg.Theme.Palette
	if dark {
		theme = a.darkTheme
	}
	a.mu.Unlock()
	if theme == nil {
		if dark {
			theme = terminal.DarkTheme()
		} else {
			theme = terminal.LightTheme()
		}
	}
	var palette [16]settingsui.Color
	for i := range palette {
		palette[i] = settingsui.Color(uint32(theme.Palette[i]))
	}
	if len(override) == 16 {
		for i, value := range override {
			if c, err := settingsui.ParseColor(value); err == nil {
				palette[i] = c
			}
		}
	}
	return palette
}

func paletteHex(color settingsui.Color) string {
	return fmt.Sprintf("#%06X", uint32(color)>>8)
}

func (a *App) setPaletteColor(dark bool, index int, color settingsui.Color) {
	if index < 0 || index >= 16 {
		return
	}
	palette := a.effectivePalette(dark)
	a.updateConfig(func(c *config.Config) {
		c.Theme.Palette = make([]string, 16)
		for i, current := range palette {
			c.Theme.Palette[i] = paletteHex(current)
		}
		c.Theme.Palette[index] = paletteHex(color)
	})
}

func (a *App) restoreStandardPalette() {
	a.updateConfig(func(c *config.Config) {
		c.Theme.Palette = append([]string(nil), standardANSIPalette[:]...)
	})
}

func (a *App) followThemePalette() {
	a.updateConfig(func(c *config.Config) { c.Theme.Palette = nil })
}

func (a *App) paletteSettingsItem(m messages.SettingsText) settingsui.SettingsItem {
	return settingsui.SettingsItem{
		ID: "palette", Title: m.PaletteTitle, Description: m.PaletteNote,
		Keywords: []string{"ansi", "palette", "color", "terminal", "颜色", "色板"},
		Stacked:  true,
	}
}
