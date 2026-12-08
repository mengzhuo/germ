package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
)

// textOf returns a read-only row's text, or "" for another control.
func textOf(n core.Node) string {
	switch t := n.(type) {
	case core.Text:
		return t.Content
	case ui.Link:
		return t.Text
	}
	return ""
}

// TestAboutListsVersionRuntimeAndLicenses checks the About page carries what
// it promises: the build's version, the Go runtime, and the third-party
// licenses Germ ships under.
func TestAboutListsVersionRuntimeAndLicenses(t *testing.T) {
	a := New(Options{Config: config.Default(), Version: "9.9.9", Homepage: "https://example.test/germ"})
	var about ui.SettingsCategory
	found := false
	for _, c := range a.settingsCategories(a.messages().Settings) {
		if c.ID == "about" {
			about, found = c, true
		}
	}
	if !found {
		t.Fatal("the panel has no About category")
	}

	items := map[string]ui.SettingsItem{}
	for _, g := range about.Groups {
		for _, it := range g.Items {
			items[it.ID] = it
		}
	}
	if got := textOf(items["version"].Control); got != "9.9.9" {
		t.Errorf("version row shows %q, want 9.9.9", got)
	}
	if got := textOf(items["homepage"].Control); got != "https://example.test/germ" {
		t.Errorf("homepage row shows %q", got)
	}
	if got := textOf(items["go-runtime"].Control); !strings.Contains(got, runtime.Version()) {
		t.Errorf("Go row shows %q, want the runtime version %q", got, runtime.Version())
	}
	for _, c := range aboutComponents {
		id := "license-" + c.ID
		got, ok := items[id]
		if !ok {
			t.Errorf("no %s row", id)
			continue
		}
		want := c.License
		if c.Version != "" {
			want = c.Version + " · " + c.License
		}
		if got.Description != want {
			t.Errorf("%s = %q, want %q", id, got.Description, want)
		}
		link, ok := got.Control.(ui.Link)
		if !ok || link.Href != c.Site || !strings.HasPrefix(c.Site, "https://") {
			t.Errorf("%s site = %#v, want a link to %s", id, got.Control, c.Site)
		}
	}
}

// TestAboutVersionFallsBackToDev checks an unversioned build says so rather
// than showing an empty row.
func TestAboutVersionFallsBackToDev(t *testing.T) {
	a := New(Options{Config: config.Default()})
	if got := a.version(); got != "dev" {
		t.Errorf("version = %q, want dev", got)
	}
}

// TestAboutComponentVersionsMatchGoMod keeps the About table's versions equal
// to what go.mod requires: vendoring leaves them out of the binary's build
// information, so the table names them itself.
func TestAboutComponentVersionsMatchGoMod(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod := string(data)
	for _, c := range aboutComponents {
		if c.Module == "" {
			continue
		}
		if !strings.Contains(mod, c.Module+" "+c.Version) {
			t.Errorf("go.mod does not require %s %s", c.Module, c.Version)
		}
	}
}
