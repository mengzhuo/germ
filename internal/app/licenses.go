package app

import (
	"embed"

	"github.com/mengzhuo/germ/internal/settingsui"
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

// licenseTexts are the About page's folding boxes, one per project (never per
// licence type): the project, its heading and the file holding its licence.
var licenseTexts = []struct {
	ID, Title, File string
}{
	{"germ", "Germ", "germ.txt"},
	{"gio", "Gio", "gio.txt"},
	{"govt", "govt", "govt.txt"},
	{"nsgo", "NSGo terminal engine", "nsgo-terminal.txt"},
	{"mcp", "modelcontextprotocol/go-sdk", "mcp.txt"},
	{"ghostty", "Ghostty themes", "ghostty-themes.txt"},
	{"lucide", "Lucide icons", "lucide.txt"},
}

// licenseTextItems makes the boxes, one open at a time: the licence's own
// text in a code block, headed by its name.
func (a *App) licenseTextItems() []settingsui.SettingsItem {
	items := make([]settingsui.SettingsItem, 0, len(licenseTexts))
	for _, t := range licenseTexts {
		text := licenseText(t.File)
		if text == "" {
			continue
		}
		items = append(items, settingsui.SettingsItem{
			ID: "text-" + t.ID, Title: t.Title,
			Content: settingsui.Collapsible{Text: t.Title, Body: text, TestID: "license-text-" + t.ID},
		})
	}
	return items
}
