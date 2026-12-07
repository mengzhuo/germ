package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFontPickerSearchesAndClears(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "font")

	app.Press("id:set-font-family")
	app.Type("role:textbox Search fonts", "Consolas")
	app.Press("role:option Consolas")
	app.WaitUntil(5*time.Second, func() bool { return a.config().Font.Family == "Consolas" })

	app.Press("role:button Clear")
	app.WaitUntil(5*time.Second, func() bool { return a.config().Font.Family == "" })
	saved, err := config.LoadFile(path)
	if err != nil || saved.Font.Family != "" {
		t.Fatalf("saved family = %q, err = %v", saved.Font.Family, err)
	}
}

func TestFontPickerFallsBackToInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	a := New(Options{
		Config: config.Default(), ConfigPath: path, Shell: uiShell(t),
		Open: func(terminal.Options) (Session, error) { return &fakeSession{}, nil },
	})
	a.fontSource = func() []fontFamily { return nil }
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
	page(app, "font")

	app.Clear("id:set-font-family")
	app.Type("id:set-font-family", "Custom Fallback")
	if got := a.config().Font.Family; got != "Custom Fallback" {
		t.Fatalf("family = %q", got)
	}
}
