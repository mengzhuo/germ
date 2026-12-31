package vt

import "testing"

func TestTerminalTextJoinsSoftWrappedRows(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "soft wrapped words", input: "hello world!", want: "hello world!"},
		{name: "hard newline", input: "aaa\r\nbbbccc", want: "aaa\nbbbccc"},
		{name: "spaces at soft wrap", input: "ab   cd", want: "ab   cd"},
		{name: "spaces at hard newline", input: "ab   \r\ncd", want: "ab\ncd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term, err := NewTerminal(5, 4, Effects{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(term.Free)
			term.Write([]byte(tt.input))
			if got := term.Text(); got != tt.want {
				t.Fatalf("Text() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderStateCursorUsesViewportOffset(t *testing.T) {
	term, err := NewTerminal(20, 4, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	term.Write([]byte("0\r\n1\r\n2\r\n3\r\n4\x1b[H"))
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rs.Free)
	assertCursor := func(wantY int) {
		t.Helper()
		if err := rs.Update(term); err != nil {
			t.Fatal(err)
		}
		cursor := rs.Cursor()
		if !cursor.InView || cursor.Y != wantY {
			t.Fatalf("cursor = %+v, want visible Y %d", cursor, wantY)
		}
	}
	assertCursor(0)
	term.ScrollBy(-1)
	assertCursor(1)
	term.ScrollToBottom()
	assertCursor(0)
}

func TestGestureLineSelectionUsesColumnsAndDirection(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	term.Write([]byte("zero\r\none\r\ntwo"))
	gesture, err := NewGesture(1000, 4)
	if err != nil {
		t.Fatal(err)
	}
	anchor, ok := term.CellAt(2, 1)
	if !ok {
		t.Fatal("missing anchor cell")
	}
	gesture.Press(term, anchor, 16, 16, 1)
	gesture.Press(term, anchor, 16, 16, 2)
	sel, ok := gesture.Press(term, anchor, 16, 16, 3)
	if !ok {
		t.Fatal("triple-click did not select a line")
	}
	assertSelection := func(sel Selection, startRow, startCol, endRow, endCol int) {
		t.Helper()
		if sel.start.row != startRow || sel.start.col != startCol || sel.end.row != endRow || sel.end.col != endCol {
			t.Fatalf("selection = (%d,%d)-(%d,%d), want (%d,%d)-(%d,%d)",
				sel.start.row, sel.start.col, sel.end.row, sel.end.col, startRow, startCol, endRow, endCol)
		}
	}
	assertSelection(sel, 1, 0, 1, 79)
	geometry := Geometry{Columns: 80, CellWidth: 8, Height: 24 * 16}
	above, ok := term.CellAt(2, 0)
	if !ok {
		t.Fatal("missing cell above anchor")
	}
	sel, ok = gesture.Drag(term, above, 16, 8, geometry, false)
	if !ok {
		t.Fatal("upward drag did not select lines")
	}
	assertSelection(sel, 0, 0, 1, 79)
	below, ok := term.CellAt(2, 2)
	if !ok {
		t.Fatal("missing cell below anchor")
	}
	sel, ok = gesture.Drag(term, below, 16, 40, geometry, false)
	if !ok {
		t.Fatal("downward drag did not select lines")
	}
	assertSelection(sel, 1, 0, 2, 79)
}
