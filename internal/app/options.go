package app

import (
	"math"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/settingsui"
	"github.com/mengzhuo/germ/internal/terminal"
)

// cursor maps the setting to the engine's cursor shape.
func cursor(name string) terminal.CursorStyle {
	switch name {
	case "bar":
		return terminal.CursorBar
	case "underline":
		return terminal.CursorUnderline
	}
	return terminal.CursorBlock
}

// wheelSpeed maps the setting to the terminal view's scrolling multiplier.
// A zero or invalid value leaves the engine's normal speed.
func wheelSpeed(rate float64) float64 {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 1
	}
	return rate
}

// wheelInvert reports whether the setting asks for reversed scrolling.
func wheelInvert(direction string) bool {
	return direction == config.WheelDirectionInverted
}

// themes loads the colours the settings name, for both appearances, and
// reports the first name that is not a theme. A name that does not load
// leaves that appearance to the terminal's own colours, which is never worse
// than refusing to start.
func themes(cfg config.Config) (light, dark *terminal.Theme, err error) {
	var firstErr error
	load := func(name string, dark bool) *terminal.Theme {
		var theme *terminal.Theme
		if name == "" {
			if len(cfg.Theme.Palette) == 0 {
				return nil
			}
			if dark {
				theme = terminal.DarkTheme()
			} else {
				theme = terminal.LightTheme()
			}
		} else {
			loaded, loadErr := terminal.GhosttyTheme(name)
			if loadErr != nil {
				if firstErr == nil {
					firstErr = loadErr
				}
				return nil
			}
			theme = loaded
		}
		if len(cfg.Theme.Palette) != 16 {
			return theme
		}
		var palette [16]terminal.Color
		for i, value := range cfg.Theme.Palette {
			c, parseErr := settingsui.ParseColor(value)
			if parseErr != nil {
				return theme
			}
			palette[i] = terminal.Color(uint32(c))
		}
		copy := *theme
		copy.Palette = palette
		return &copy
	}
	light = load(cfg.Theme.NameFor(false), false)
	dark = load(cfg.Theme.NameFor(true), true)
	return light, dark, firstErr
}
