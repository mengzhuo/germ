package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
)

// TestTerminalSettingsWithRealSession opens the terminal settings while a
// real terminal is producing output, without creating a desktop window.
func TestTerminalSettingsWithRealSession(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
	page(app, "terminal")
	for _, id := range []string{"set-cursor", "set-right-click", "set-menu-style", "set-radial-size", "set-radial-padding", "menu-item-copy"} {
		app.Find("id:" + id)
	}
}
