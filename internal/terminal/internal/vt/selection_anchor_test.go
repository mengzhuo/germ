package vt

import (
	"strings"
	"testing"
)

func TestGestureAnchorFollowsLogicalLine(t *testing.T) {
	term, err := NewTerminal(8, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	term.SetScrollbackRows(4)
	term.Write([]byte("one\r\ntwo\r\nthree"))
	g, err := NewGesture(500, 1)
	if err != nil {
		t.Fatal(err)
	}
	ref, ok := term.CellAt(0, 1) // the row holding "two"
	if !ok {
		t.Fatal("anchor cell missing")
	}
	g.Press(term, ref, 0, 0, 1000) // first click only arms the gesture
	if _, ok := g.Press(term, ref, 0, 0, 1100); !ok {
		t.Fatal("double click did not select a word")
	}
	// Reflow changes the physical rows while keeping logical line IDs.
	if err := term.Resize(4, 3, 8, 16); err != nil {
		t.Fatal(err)
	}
	sel, ok := g.Drag(term, ref, 0, 0, Geometry{Columns: 8, CellWidth: 1, Height: 3}, false)
	if !ok {
		t.Fatal("drag did not select")
	}
	text := term.core.HistoryRowText(sel.start.row)
	if !strings.Contains(text, "two") {
		t.Fatalf("anchor drifted to %q, want the row containing two", text)
	}
}
