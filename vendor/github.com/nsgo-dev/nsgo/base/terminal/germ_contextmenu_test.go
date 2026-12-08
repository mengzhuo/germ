package terminal

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// TestGermCapturedContextMenuAsksTheApp checks that a program capturing the
// mouse does not swallow the secondary click the app may want: the view asks
// the app, which decides whether the click makes the menu its own.
func TestGermCapturedContextMenuAsksTheApp(t *testing.T) {
	var got []core.Modifiers
	app, term, _, _ := behaviorMouseApp(t, func(v *View) {
		v.RightClickAction = RightClickIgnore
		v.ContextMenu = func(e core.ContextMenuEvent) { got = append(got, e.Modifiers) }
	})
	behaviorMouseMode(app, term, "\x1b[?1000h\x1b[?1006h", true)
	app.RightClick("id:terminal-screen")
	if len(got) != 1 {
		t.Fatalf("a captured right click asked the app %d times, want once", len(got))
	}
	app.RightClick("id:terminal-screen")
	if len(got) != 2 {
		t.Fatalf("a second captured right click asked the app %d times, want two", len(got))
	}
}
