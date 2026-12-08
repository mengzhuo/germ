package terminal

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal/internal/vt"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// behaviorConn is a remote session whose input and output tests control.
type behaviorConn struct {
	*io.PipeReader
	show *io.PipeWriter
	mu   sync.Mutex
	sent bytes.Buffer
}

func newBehaviorConn() *behaviorConn {
	r, w := io.Pipe()
	return &behaviorConn{PipeReader: r, show: w}
}

func (c *behaviorConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sent.Write(p)
}

func (c *behaviorConn) take() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sent.String()
	c.sent.Reset()
	return s
}

func (c *behaviorConn) Close() error { return c.show.Close() }

func behaviorMouseApp(t *testing.T, configure ...func(*View)) (*nsgotest.App, *Terminal, *behaviorConn, *Ref) {
	t.Helper()
	conn := newBehaviorConn()
	term, err := New(Options{Conn: conn})
	if err != nil {
		if !vt.Supported {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	ref := &Ref{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		view := View{Terminal: term, Ref: ref, TestID: "terminal",
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}}
		for _, change := range configure {
			change(&view)
		}
		return view
	}, nsgotest.Size(640, 320), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	app.WaitUntil(5*time.Second, func() bool { return len(app.Query("id:terminal-screen")) == 1 && ref.v.cols > 0 })
	return app, term, conn, ref
}

func behaviorMouseAt(app *nsgotest.App, ref *Ref, col, row int) core.Point {
	var point core.Point
	app.Post(func() {
		v := ref.v
		point = core.Point{X: core.Points(v.padX + (float32(col)+.5)*v.cellW), Y: core.Points(float64(v.padY+(float32(row)+.5)*v.cellH) + v.scrollY)}
	})
	app.Settle()
	return point
}

func behaviorMouseInput(t *testing.T, app *nsgotest.App, term *Terminal, conn *behaviorConn, want string) {
	t.Helper()
	const marker = "\x00germ-mouse-input-barrier\x00"
	term.Send([]byte(marker))
	var got string
	app.WaitUntil(5*time.Second, func() bool { got += conn.take(); return strings.Contains(got, marker) })
	got = strings.TrimSuffix(got, marker)
	if got != want {
		t.Fatalf("program input = %q, want %q", got, want)
	}
}

func behaviorMouseMode(app *nsgotest.App, term *Terminal, sequence string, capture bool) {
	term.Feed([]byte(sequence))
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:terminal-screen").Events.Has(driver.EventWheel) == capture })
	app.Settle()
}

// A program that captures the mouse owns the secondary click; the ref says
// so, which is how Germ decides whose menu a right click opens.
func TestGermMouseCaptured(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	if ref.MouseCaptured() {
		t.Fatal("captured before the program asked")
	}
	behaviorMouseMode(app, term, "[?1000h[?1006h", true)
	if !ref.MouseCaptured() {
		t.Fatal("not captured while the program has mouse tracking on")
	}
	behaviorMouseMode(app, term, "[?1000l[?1006l", false)
	if ref.MouseCaptured() {
		t.Fatal("still captured after the program let the mouse go")
	}
}

func TestGermCopyOnSelect(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(map[bool]string{true: "enabled", false: "disabled"}[enabled], func(t *testing.T) {
			app, term, _, ref := behaviorMouseApp(t, func(v *View) { v.CopyOnSelect = enabled })
			term.Feed([]byte("hello world"))
			app.Settle()
			app.Clipboard = "keep"
			start := behaviorMouseAt(app, ref, 0, 0)
			end := behaviorMouseAt(app, ref, 5, 0)
			app.Post(func() {
				ref.v.pressDown(core.PressEvent{Position: start})
				ref.v.mouseMove(core.MouseEvent{Position: end})
				ref.v.pressUp(core.PressEvent{Position: end})
			})
			app.Settle()
			if enabled && !strings.Contains(app.Clipboard, "hello") {
				t.Fatalf("selection copy = %q, want hello", app.Clipboard)
			}
			if !enabled && app.Clipboard != "keep" {
				t.Fatalf("disabled selection changed clipboard to %q", app.Clipboard)
			}

			app.Clipboard = "keep-after-click"
			app.PressAt("id:terminal-screen", behaviorMouseAt(app, ref, 8, 0))
			app.Settle()
			if app.Clipboard != "keep-after-click" {
				t.Fatalf("click without a selection changed clipboard to %q", app.Clipboard)
			}
		})
	}
}

func TestGermMiddleClickPaste(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action MiddleClickAction
		want   string
	}{
		{name: "paste", action: MiddleClickPaste, want: "middle\rpaste"},
		{name: "ignore", action: MiddleClickIgnore},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, term, conn, ref := behaviorMouseApp(t, func(v *View) { v.MiddleClickAction = tc.action })
			app.Clipboard = tc.want
			point := behaviorMouseAt(app, ref, 2, 1)
			app.MouseDownAt("id:terminal-screen", point, core.MouseButtonMiddle)
			app.MouseUpAt("id:terminal-screen", point, core.MouseButtonMiddle)
			behaviorMouseInput(t, app, term, conn, tc.want)
		})
	}
}

func TestGermMiddleClickPastesWhileCaptured(t *testing.T) {
	// A desktop's middle button is a paste button: a program that captures
	// the mouse does not take it, unlike the other buttons.
	app, term, conn, ref := behaviorMouseApp(t, func(v *View) { v.MiddleClickAction = MiddleClickPaste })
	behaviorMouseMode(app, term, "\x1b[?1000h\x1b[?1006h", true)
	point := behaviorMouseAt(app, ref, 25, 2)
	app.Clipboard = "middle-paste"
	app.MouseDownAt("id:terminal-screen", point, core.MouseButtonMiddle)
	app.MouseUpAt("id:terminal-screen", point, core.MouseButtonMiddle)
	behaviorMouseInput(t, app, term, conn, "middle-paste")
}

func TestGermMiddleClickIgnoreLetsTheProgramReport(t *testing.T) {
	app, term, conn, ref := behaviorMouseApp(t, func(v *View) { v.MiddleClickAction = MiddleClickIgnore })
	behaviorMouseMode(app, term, "\x1b[?1000h\x1b[?1006h", true)
	point := behaviorMouseAt(app, ref, 25, 2)
	app.Clipboard = "must-not-paste"
	app.MouseDownAt("id:terminal-screen", point, core.MouseButtonMiddle)
	behaviorMouseInput(t, app, term, conn, "\x1b[<1;26;3M")
	app.MouseUpAt("id:terminal-screen", point, core.MouseButtonMiddle)
	behaviorMouseInput(t, app, term, conn, "\x1b[<1;26;3m")
}

func TestGermContextMenuEscapeRestoresTerminalFocus(t *testing.T) {
	app, _, _, ref := behaviorMouseApp(t, func(v *View) { v.RightClickAction = RightClickContextMenu })
	app.Post(ref.Focus)
	app.Settle()
	app.RightClick("id:terminal-screen")
	app.WaitUntil(2*time.Second, func() bool {
		// Copy is disabled without a selection, so Paste is the first stop.
		return app.Exists("id:terminal-menu-paste") && app.Find("id:terminal-menu-paste").Focused
	})
	app.Key("escape")
	app.WaitForGone("id:terminal-menu-copy", 2*time.Second)
	for _, view := range app.Query("role:textbox") {
		if view.Focused {
			return
		}
	}
	t.Fatal("closing the context menu did not restore terminal focus")
}
