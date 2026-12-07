package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/shell"
)

// TestUpdateConfigPersists checks that a panel change is what the app then
// runs with and what the settings file holds.
func TestUpdateConfigPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	a := New(Options{Config: config.Default(), ConfigPath: path})
	a.updateConfig(func(c *config.Config) { c.Font.Size = 20 })
	if got := a.config().Font.Size; got != 20 {
		t.Fatalf("the app runs with font size %v, want 20", got)
	}
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("reading the saved settings: %v", err)
	}
	if loaded.Font.Size != 20 {
		t.Errorf("the file holds font size %v, want 20", loaded.Font.Size)
	}
}

// TestUpdateConfigKeepsValuesValid checks that a change the settings
// cannot hold becomes the default, as a hand-edited file's would.
func TestUpdateConfigKeepsValuesValid(t *testing.T) {
	a := New(Options{Config: config.Default()})
	a.updateConfig(func(c *config.Config) { c.Font.Size = 999 })
	if got := a.config().Font.Size; got != config.Default().Font.Size {
		t.Errorf("an out-of-range size left %v, want the default %v", got, config.Default().Font.Size)
	}
}

// TestUpdateConfigSwitchesLanguage checks that a language change rewords
// the window at once.
func TestUpdateConfigSwitchesLanguage(t *testing.T) {
	a := New(Options{Config: config.Default()})
	a.updateConfig(func(c *config.Config) { c.Lang = "zh" })
	if got := a.messages().NewTab; got != "新建标签页" {
		t.Errorf("after switching to zh the tab button says %q", got)
	}
}

// TestUpdateConfigLoadsATheme checks that naming a theme loads its colors
// for the views built after.
func TestUpdateConfigLoadsATheme(t *testing.T) {
	a := New(Options{Config: config.Default()})
	if a.darkTheme != nil {
		t.Fatal("the default settings name no theme")
	}
	a.updateConfig(func(c *config.Config) { c.Theme.Dark = "Dracula" })
	if a.darkTheme == nil {
		t.Error("naming a dark theme did not load it")
	}
	if a.ThemeError() != nil {
		t.Errorf("loading a real theme reported %v", a.ThemeError())
	}
}

// TestUpdateConfigWithoutAPathOnlyRuns checks that without a settings
// file a change still takes effect for the run.
func TestUpdateConfigWithoutAPathOnlyRuns(t *testing.T) {
	a := New(Options{Config: config.Default()})
	a.updateConfig(func(c *config.Config) { c.Cursor = "bar" })
	if got := a.config().Cursor; got != "bar" {
		t.Errorf("the app runs with cursor %q, want bar", got)
	}
}

// TestSettingsPanelOpensAndEdits drives the panel without a window: the
// gear opens it, and a switch there changes and saves the settings.
func TestSettingsPanelOpensAndEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	a := New(Options{
		Config:     config.Default(),
		ConfigPath: path,
		Shell:      shell.Shell{Name: "Bash", Kind: shell.KindBash, Path: "/bin/bash"},
		Open: func(o terminal.Options) (Session, error) {
			return &fakeSession{lastOpt: o}, nil
		},
	})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.Find("id:open-settings")
	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })

	// The sidebar lists the five categories.
	for _, id := range []string{"general", "appearance", "font", "terminal", "shell"} {
		app.Find("id:settings-nav-" + id)
	}

	// A switch on the font page changes the settings and saves them.
	app.Press("id:settings-nav-font")
	app.Find("id:set-font-italic")
	app.Press("id:set-font-italic")
	app.WaitUntil(5*time.Second, func() bool { return a.config().Font.Italic })

	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("reading the saved settings: %v", err)
	}
	if !loaded.Font.Italic {
		t.Error("the file does not hold the switch's change")
	}

	// Closing the panel leaves the sessions' window.
	app.Press("id:settings-close")
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:germ-settings-panel") })
}

// TestSettingsSearchFindsARow checks the panel's search: a word narrows
// the rows to the ones it names.
func TestSettingsSearchFindsARow(t *testing.T) {
	a := New(Options{
		Config: config.Default(),
		Shell:  shell.Shell{Name: "Bash", Kind: shell.KindBash, Path: "/bin/bash"},
		Open: func(o terminal.Options) (Session, error) {
			return &fakeSession{lastOpt: o}, nil
		},
	})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })

	app.Type("id:settings-search", "cursor")
	app.Find("id:settings-terminal-cursor")
	if app.Exists("id:settings-font-italic") {
		t.Error("a search for cursor still shows the italic row")
	}
}
