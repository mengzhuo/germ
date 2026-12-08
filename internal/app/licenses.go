package app

import (
	"embed"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// licenseFiles are the licence texts Germ ships: each component's own, as
// its module carries it.
//
//go:embed licenses/*.txt
var licenseFiles embed.FS

// licenseText reads one licence text the binary carries.
func licenseText(name string) string {
	data, err := licenseFiles.ReadFile("licenses/" + name)
	if err != nil {
		return ""
	}
	return string(data)
}

// licenseTexts are the About page's folding boxes: the component, its heading
// and the file holding its licence.
var licenseTexts = []struct {
	ID, Title, File string
}{
	{"apache", "Apache-2.0", "apache-2.0.txt"},
	{"mit", "MIT", "mit.txt"},
	{"mcp", "modelcontextprotocol/go-sdk", "mcp.txt"},
	{"ghostty", "Ghostty themes", "ghostty-themes.txt"},
	{"lucide", "Lucide icons", "lucide.txt"},
}

// licenseTextItems makes the boxes, one open at a time: the licence's own
// text in a code block, headed by its name.
func (a *App) licenseTextItems() []ui.SettingsItem {
	items := make([]ui.SettingsItem, 0, len(licenseTexts))
	for i, t := range licenseTexts {
		index := i
		text := licenseText(t.File)
		if text == "" {
			continue
		}
		items = append(items, ui.SettingsItem{
			ID: "text-" + t.ID, Title: t.Title,
			Content: ui.Collapsible{
				Text: t.Title,
				Open: func() bool { return a.licenseOpen != nil && a.licenseOpen.Get() == index },
				OnOpenChange: func(open bool) {
					if a.licenseOpen == nil {
						return
					}
					a.licenseOpen.Set(-1)
					if open {
						a.licenseOpen.Set(index)
					}
				},
				TestID: "license-text-" + t.ID,
				Content: core.Input{DefaultValue: text, Readonly: true, Multiline: true, HideCaret: true,
					Style: ui.TypeCode.Merge(core.Style{Padding: core.All(8), Height: core.Pt(260)})},
			},
		})
	}
	return items
}
