package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
)

// TestResizeFollowsTheWindow checks that growing and shrinking the window
// resizes the terminal grid, which is what maximizing relies on.
func TestResizeFollowsTheWindow(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root,
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })

	a.mu.Lock()
	tb := a.tabs[a.active]
	a.mu.Unlock()
	term, ok := tb.term.(*terminal.Terminal)
	if !ok {
		t.Fatalf("session is %T, want a terminal", tb.term)
	}
	startCols, startRows := term.Size()

	app.Resize(2000, 1200)
	app.WaitUntil(5*time.Second, func() bool {
		cols, rows := term.Size()
		return cols > startCols && rows > startRows
	})
	grownCols, grownRows := term.Size()
	if grownCols <= startCols || grownRows <= startRows {
		t.Fatalf("after growing to 2000x1200 the grid is %dx%d, was %dx%d", grownCols, grownRows, startCols, startRows)
	}

	app.Resize(900, 600)
	app.WaitUntil(5*time.Second, func() bool {
		cols, rows := term.Size()
		return cols < grownCols || rows < grownRows
	})
	if cols, rows := term.Size(); cols >= grownCols || rows >= grownRows {
		t.Fatalf("after shrinking to 900x600 the grid is %dx%d, was %dx%d", cols, rows, grownCols, grownRows)
	}
}
