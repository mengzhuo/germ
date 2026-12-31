package terminal

import "testing"

func TestSetRedrawCallback(t *testing.T) {
	term := newSnapshotTestTerminal(t, 20, 4)
	n := 0
	term.SetRedraw(func() { n++ })
	term.Feed([]byte("x"))
	if n == 0 {
		t.Fatal("Feed did not invoke the redraw callback")
	}
	term.SetRedraw(nil)
	n = 0
	term.Feed([]byte("y"))
	if n != 0 {
		t.Fatalf("cleared redraw callback invoked %d times", n)
	}
}
