package app

import (
	"github.com/mengzhuo/germ/internal/messages"
	ui "github.com/mengzhuo/germ/internal/settingsui"
)

// fonts enumerates once per window; tests replace fontSource before this call.
func (a *App) fonts() []fontFamily {
	a.fontsOnce.Do(func() {
		source := a.fontSource
		if source == nil {
			source = platformFonts
		}
		a.fontList = source()
	})
	return a.fontList
}

// makeFontOptions gives every family a searchable label, a stable group and
// a specimen rendered in that family.
func makeFontOptions(found []fontFamily, current string, m messages.SettingsText) []ui.Option[string] {
	families := normalizeFonts(found, current)
	options := make([]ui.Option[string], 0, len(families))
	for _, family := range families {
		group := m.FontOtherGroup
		if family.current {
			group = m.FontCurrentGroup
		} else if family.monospace {
			group = m.FontMonospaceGroup
		}
		options = append(options, ui.Option[string]{
			Value: family.name,
			Label: family.name,
			Group: group,
		})
	}
	return options
}
