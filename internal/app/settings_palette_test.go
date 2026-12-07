package app

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/mengzhuo/germ/internal/config"
)

func TestPaletteSettingsEditPresetAndFollowTheme(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "appearance")
	for i := range 16 {
		if !app.Exists(fmt.Sprintf("id:set-palette-%d", i)) {
			t.Fatalf("ANSI color %d has no editor", i)
		}
	}
	if got := a.config().Theme.Palette; len(got) != 0 {
		t.Fatalf("default palette = %v, want theme inheritance", got)
	}
	wells := a.paletteWells(false)
	if len(wells) != 16 {
		t.Fatalf("palette editors = %d, want 16", len(wells))
	}
	original := terminal.LightTheme()
	for i, well := range wells {
		if !well.Picker.NoAlpha {
			t.Errorf("ANSI color %d allows alpha", i)
		}
		if got := well.Value(); got != original.Palette[i] {
			t.Errorf("ANSI color %d = %v, want theme color %v", i, got, original.Palette[i])
		}
	}

	wells[2].Picker.OnChange(core.RGB(0x123456), "#123456")
	cfg := a.config()
	if len(cfg.Theme.Palette) != 16 || cfg.Theme.Palette[2] != "#123456" {
		t.Fatalf("first palette edit = %v", cfg.Theme.Palette)
	}
	if a.lightTheme == nil || a.lightTheme.Palette[2] != core.RGB(0x123456) || a.lightTheme.Background != original.Background {
		t.Fatalf("effective edited theme = %+v", a.lightTheme)
	}
	for i, value := range original.Palette {
		if i != 2 && a.lightTheme.Palette[i] != value {
			t.Errorf("first edit changed unrelated ANSI color %d", i)
		}
	}

	nord, err := terminal.GhosttyTheme("Nord")
	if err != nil {
		t.Fatal(err)
	}
	a.updateConfig(func(c *config.Config) { c.Theme.Light = "Nord" })
	if a.lightTheme == nil || a.lightTheme.Palette[2] != core.RGB(0x123456) || a.lightTheme.Background != nord.Background {
		t.Fatalf("theme switch lost the ANSI override: %+v", a.lightTheme)
	}

	app.Press("id:set-palette-standard")
	app.Settle()
	if got := a.config().Theme.Palette; len(got) != 16 || got[0] != "#0c0c0c" || got[1] != "#c50f1f" || got[15] != "#ffffff" {
		t.Fatalf("standard palette = %v", got)
	}
	saved, err := config.LoadFile(path)
	if err != nil || len(saved.Theme.Palette) != 16 {
		t.Fatalf("saved standard palette = %v, %v", saved.Theme.Palette, err)
	}
	app.Press("id:set-palette-follow")
	app.Settle()
	if got := a.config().Theme.Palette; len(got) != 0 {
		t.Fatalf("follow theme palette = %v", got)
	}
	if a.lightTheme == nil || a.lightTheme.Palette != nord.Palette {
		t.Fatal("following the theme did not restore its ANSI colors")
	}
}
