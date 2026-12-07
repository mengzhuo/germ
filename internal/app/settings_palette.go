package app

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
)

// standardANSIPalette is Windows Terminal's Campbell palette, in ANSI order.
var standardANSIPalette = [...]string{
	"#0c0c0c", "#c50f1f", "#13a10e", "#c19c00",
	"#0037da", "#881798", "#3a96dd", "#cccccc",
	"#767676", "#e74856", "#16c60c", "#f9f1a5",
	"#3b78ff", "#b4009e", "#61d6d6", "#ffffff",
}

// effectivePalette resolves one appearance without retaining its theme or configuration slices.
func (a *App) effectivePalette(dark bool) [16]core.Color {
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
	palette := theme.Palette
	if len(override) == 16 {
		for i, value := range override {
			if color, err := core.ParseColor(value); err == nil {
				palette[i] = color
			}
		}
	}
	return palette
}

func paletteHex(color core.Color) string {
	return fmt.Sprintf("#%06X", uint32(color)>>8)
}

// paletteWells returns controls in black through bright-white ANSI order.
func (a *App) paletteWells(dark bool) []ui.ColorWell {
	wells := make([]ui.ColorWell, 16)
	for i := range wells {
		i := i
		wells[i] = ui.ColorWell{
			Value: func() core.Color { return a.effectivePalette(dark)[i] },
			Picker: ui.ColorPicker{
				NoAlpha: true,
				OnChange: func(color core.Color, _ string) {
					a.setPaletteColor(dark, i, color)
				},
			},
			Label:  fmt.Sprintf("ANSI %d", i),
			TestID: fmt.Sprintf("set-palette-%d", i),
		}
	}
	return wells
}

func (a *App) setPaletteColor(dark bool, index int, color core.Color) {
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

func (a *App) paletteControl(cx *core.Scope) core.Node {
	a.configLive()
	dark := cx.Dark()
	wells := a.paletteWells(dark)
	rows := make([]core.Node, 0, 3)
	for start := 0; start < len(wells); start += 8 {
		children := make([]core.Node, 0, 8)
		for _, well := range wells[start : start+8] {
			children = append(children, well)
		}
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: children})
	}
	m := a.messages().Settings
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8, Wrap: core.Wrap}, Children: []core.Node{
		ui.Button{Text: m.PaletteStandard, OnPress: a.restoreStandardPalette, TestID: "set-palette-standard"},
		ui.Button{Text: m.PaletteFollow, OnPress: a.followThemePalette, TestID: "set-palette-follow"},
	}})
	return core.View{Style: core.Style{Width: core.Pct(100), Gap: 12}, Children: rows}
}

func (a *App) paletteSettingsItem(m messages.SettingsText) ui.SettingsItem {
	return ui.SettingsItem{
		ID: "palette", Title: m.PaletteTitle, Description: m.PaletteNote,
		Keywords: []string{"ansi", "palette", "color", "terminal", "颜色", "色板"},
		Control:  core.Func(a.paletteControl), Stacked: true,
	}
}
