package app

import (
	"math"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/mengzhuo/germ/internal/config"
)

// appearance maps the setting to the engine's, and reports whether the
// setting names one at all: "auto" leaves the system's.
func appearance(name string) (core.Appearance, bool) {
	switch name {
	case "light":
		return core.AppearanceLight, true
	case "dark":
		return core.AppearanceDark, true
	}
	return 0, false
}

// font maps the setting to the engine's. A zero size leaves the engine's
// 13 points.
func font(f config.Font) core.Font {
	out := core.Font{Family: f.Family, Italic: f.Italic}
	if f.Size > 0 {
		out.Size = core.Points(f.Size)
	}
	return out
}

// padding maps the setting, in points.
func padding(p config.Padding) terminal.Padding {
	return terminal.Padding{X: core.Points(p.X), Y: core.Points(p.Y)}
}

// cursor maps the setting to the engine's.
func cursor(name string) terminal.CursorStyle {
	switch name {
	case "bar":
		return terminal.CursorBar
	case "underline":
		return terminal.CursorUnderline
	}
	return terminal.CursorBlock
}

// rightClick maps the setting to the engine's action for a terminal that
// shows no menu of Germ's own.
func rightClick(name string) terminal.RightClickAction {
	switch name {
	case "paste":
		return terminal.RightClickPaste
	case "copy":
		return terminal.RightClickCopy
	case "copy-or-paste":
		return terminal.RightClickCopyOrPaste
	case "ignore":
		return terminal.RightClickIgnore
	}
	return terminal.RightClickContextMenu
}

// middleClick maps the setting to the engine's uncaptured middle-click action.
func middleClick(name string) terminal.MiddleClickAction {
	if name == "ignore" {
		return terminal.MiddleClickIgnore
	}
	return terminal.MiddleClickPaste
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

// themes loads the colors the settings name, for both appearances, and
// reports the first name that is not a theme. A name that does not load
// leaves that appearance to the terminal's own colors, which is never worse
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
		var palette [16]core.Color
		for i, value := range cfg.Theme.Palette {
			color, parseErr := core.ParseColor(value)
			if parseErr != nil {
				return theme
			}
			palette[i] = color
		}
		copy := *theme
		copy.Palette = palette
		return &copy
	}
	light = load(cfg.Theme.NameFor(false), false)
	dark = load(cfg.Theme.NameFor(true), true)
	return light, dark, firstErr
}
