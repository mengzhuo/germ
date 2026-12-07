package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
)

// TestThemeSwitchDoesNotCrash switches the terminal's theme with a real
// session behind the panel: the view must take the new colors without a
// crash.
func TestThemeSwitchDoesNotCrash(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })

	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
	app.Press("id:settings-nav-appearance")
	app.Settle()

	// Choose the second theme in the dark picker (the first option is the
	// terminal's own colors).
	app.Press("id:set-theme-dark")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:set-theme-dark-1") })
	app.Press("id:set-theme-dark-1")

	app.WaitUntil(5*time.Second, func() bool { return a.config().Theme.Dark != "" })
	t.Logf("dark theme is now %q", a.config().Theme.Dark)
	app.Settle()

	// And the light one, for the other appearance's path.
	app.Press("id:set-theme-light")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:set-theme-light-1") })
	app.Press("id:set-theme-light-1")
	app.WaitUntil(5*time.Second, func() bool { return a.config().Theme.Light != "" })
	app.Settle()
}

// TestTitleChangeKeepsTheThemePickerOpen is the regression test for
// rebuilding the settings dialog on every session event: a shell updates
// its title on every prompt, and that must not remount the dialog under
// an open picker.
func TestTitleChangeKeepsTheThemePickerOpen(t *testing.T) {
	var session *fakeSession
	a := New(Options{
		Config: config.Default(),
		Shell:  uiShell(t),
		Open: func(o terminal.Options) (Session, error) {
			session = &fakeSession{lastOpt: o}
			return session, nil
		},
	})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
	app.Press("id:settings-nav-appearance")
	app.Settle()
	app.Press("id:set-theme-dark")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:set-theme-dark-1") })

	// The session reports a new title, as a shell does on every prompt.
	session.lastOpt.OnTitle(`C:\Users\ada\other`)
	app.Settle()

	if !app.Exists("id:set-theme-dark-1") {
		t.Fatal("a session's title change closed the theme picker")
	}
	app.Press("id:set-theme-dark-1")
	app.WaitUntil(5*time.Second, func() bool { return a.config().Theme.Dark != "" })
}

// TestThemeSwitchUnderLoad switches themes back and forth while the
// session is printing, the moment a palette swap could meet the
// emulator's own work.
func TestThemeSwitchUnderLoad(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	sh := uiShell(t)
	sh.Args = []string{"/K", `dir /s C:\Windows`}
	a := New(Options{Config: config.Default(), Shell: sh, Dir: "."})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })

	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
	app.Press("id:settings-nav-appearance")
	app.Settle()

	themes := terminal.GhosttyThemes()
	for i := 0; i < 12; i++ {
		name := themes[(i*47)%len(themes)]
		// Post, as a control's callback runs on the window's goroutine.
		app.Post(func() {
			a.updateConfig(func(c *config.Config) {
				c.Theme.Dark = name
				c.Theme.Light = name
			})
			if i%3 == 0 {
				a.updateConfig(func(c *config.Config) { c.Appearance = "dark" })
			} else if i%3 == 1 {
				a.updateConfig(func(c *config.Config) { c.Appearance = "light" })
			}
		})
		app.Settle()
		app.Advance(50 * time.Millisecond)
	}
	t.Log("12 theme swaps with a busy terminal survived")
}

// TestAppearanceSwitchDoesNotCrash flips the window between light and
// dark with a real session behind the panel.
func TestAppearanceSwitchDoesNotCrash(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })

	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })

	app.Press("id:set-appearance")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:set-appearance-2") })
	app.Press("id:set-appearance-2") // dark
	app.WaitUntil(5*time.Second, func() bool { return a.config().Appearance == "dark" })
	app.Settle()
}
