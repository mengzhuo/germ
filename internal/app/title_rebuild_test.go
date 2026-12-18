package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
)

// A title change redraws the tab strip; it must not rebuild the session
// view and discard its canvas buffers.
func TestTitleChangeDoesNotRebuildSessionView(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1180, 760))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.Settle()
	viewPointer := func() uintptr {
		return reflect.ValueOf(a.tabs[0].ref).Elem().FieldByName("v").Pointer()
	}
	before := viewPointer()
	if before == 0 {
		t.Fatal("the terminal has no view")
	}
	tm, ok := a.tabs[0].term.(*terminal.Terminal)
	if !ok {
		t.Fatal("not a terminal")
	}
	tm.Feed([]byte("\x1b]0;title rebuild probe\x07"))
	app.Advance(50 * time.Millisecond)
	app.Settle()
	a.mu.Lock()
	title := a.tabs[0].title
	a.mu.Unlock()
	if title != "title rebuild probe" {
		t.Fatalf("title = %q; the OSC title was not processed", title)
	}
	if after := viewPointer(); after != before {
		t.Fatal("the title change rebuilt the session view")
	}
}
