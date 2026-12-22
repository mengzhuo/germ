package app

import (
	"strings"

	"github.com/mengzhuo/germ/internal/settingsui"
)

// Versions of what Germ ships under other licences. A test keeps them equal
// to go.mod, which vendoring leaves out of the binary's build info.
const (
	gioVersion  = "v0.10.3"
	govtVersion = "v0.8.3"
	mcpVersion  = "v1.9.1"
)

// aboutComponent is one row of the About page's open-source table: what it
// is, which module and version, its licence, and where it lives.
type aboutComponent struct {
	ID, Name, Module, Version, License, Site string
}

// aboutComponents is the table, in the order the page shows it.
var aboutComponents = []aboutComponent{
	{"gio", "Gio", "gioui.org", gioVersion, "Unlicense OR MIT", "https://gioui.org"},
	{"nsgo", "NSGo terminal engine", "", "v0.7.0", "Apache-2.0", "https://github.com/nsgo-dev/nsgo"},
	{"govt", "govt", "github.com/mengzhuo/govt", govtVersion, "MIT", "https://github.com/mengzhuo/govt"},
	{"mcp", "modelcontextprotocol/go-sdk", "github.com/modelcontextprotocol/go-sdk", mcpVersion, "MIT / Apache-2.0", "https://github.com/modelcontextprotocol/go-sdk"},
	{"ghostty", "Ghostty themes", "", "bundled", "MIT", "https://ghostty.org"},
	{"lucide", "Lucide icons", "", "bundled", "ISC", "https://lucide.dev"},
}

// items makes the table's settings rows: the name, the version with its
// licence, and the site as a link to open.
func aboutComponentItems() []settingsui.SettingsItem {
	items := make([]settingsui.SettingsItem, 0, len(aboutComponents))
	for _, c := range aboutComponents {
		description := c.License
		if c.Version != "" {
			description = c.Version + " · " + c.License
		}
		items = append(items, settingsui.SettingsItem{
			ID: "license-" + c.ID, Title: c.Name, Description: description,
			Keywords: []string{"license", "协议", "许可证", c.Name},
			Control:  settingsui.Link{Text: strings.TrimPrefix(strings.TrimPrefix(c.Site, "https://"), "http://"), Href: c.Site, TestID: "about-site-" + c.ID},
		})
	}
	return items
}
