package app

import (
	"io"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
)

type linkConn struct {
	*io.PipeReader
	w *io.PipeWriter
}

func (c *linkConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *linkConn) Close() error                { return c.w.Close() }

// Germ's real layout, with the radial menu wrapper, still opens a URL on
// Control-click in the terminal.
func TestTerminalControlClickOpensURL(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	r, w := io.Pipe()
	conn := &linkConn{r, w}
	var term *terminal.Terminal
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: ".",
		Open: func(terminal.Options) (Session, error) {
			var err error
			term, err = terminal.New(terminal.Options{Conn: conn})
			return term, err
		}})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal-screen") && term != nil })
	term.Feed([]byte("\x1b[2J\x1b[Hhttps://app.example/doc"))
	app.Settle()
	point := core.Point{X: 8, Y: 6}
	app.PressAtWith("id:terminal-screen", point, core.Modifiers{Control: true})
	app.WaitUntil(3*time.Second, func() bool { return len(app.OpenedURLs) == 1 })
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://app.example/doc" {
		t.Fatalf("opened URLs = %v, point %+v", app.OpenedURLs, point)
	}
}
