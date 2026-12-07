package vt

import "testing"

func TestGovtSelectionTracksHistory(t *testing.T) {
	term, err := NewTerminal(10, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.Write([]byte("one\r\ntwo\r\nthree"))
	ref, ok := term.ScreenCellAt(0, 0)
	if !ok {
		t.Fatal("missing selection anchor")
	}
	term.SetSelection(&Selection{start: ref, end: ref})
	got, ok := term.SelectionText()
	if !ok || got != "o" {
		t.Fatalf("selection = %q, %v", got, ok)
	}
}

func TestGovtSelectionWordAndLine(t *testing.T) {
	term, err := NewTerminal(20, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.Write([]byte("hello world\r\nnext"))
	g, err := NewGesture(500_000_000, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Free(term)
	ref, ok := term.ScreenCellAt(1, 0)
	if !ok {
		t.Fatal("missing cell")
	}
	if _, ok := g.Press(term, ref, 1, 0, 100); ok {
		t.Fatal("plain click selected without a drag")
	}
	selection, ok := g.Press(term, ref, 1, 0, 200)
	if !ok {
		t.Fatal("double click did not select")
	}
	term.SetSelection(&selection)
	if got, _ := term.SelectionText(); got != "hello" {
		t.Fatalf("word selection = %q", got)
	}
}
