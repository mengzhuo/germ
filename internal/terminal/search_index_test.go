package terminal

import "testing"

func TestSearchIndexMapsBytesToCells(t *testing.T) {
	term := newSnapshotTestTerminal(t, 6, 2)
	term.Feed([]byte("界e\u0301x\r\nabc"))
	text, idx := buildSearchBuffer(term.term)
	wantText := "界e\u0301x\nabc"
	if text != wantText {
		t.Fatalf("search text = %q, want %q", text, wantText)
	}
	want := []gridCell{
		{0, 0}, {0, 0}, {0, 0},
		{2, 0}, {2, 0}, {2, 0},
		{3, 0}, {-1, -1},
		{0, 1}, {1, 1}, {2, 1},
	}
	if len(text) != len(want) {
		t.Fatalf("search text bytes = %d, want %d", len(text), len(want))
	}
	for off := range text {
		got, ok := idx.cellAt(text, off)
		if !ok || got != want[off] {
			t.Errorf("cellAt(%d %q) = %+v ok=%v, want %+v", off, text[off], got, ok, want[off])
		}
	}
}

func TestSearchIndexSoftWrap(t *testing.T) {
	term := newSnapshotTestTerminal(t, 5, 2)
	term.Feed([]byte("ab   cd"))
	text, idx := buildSearchBuffer(term.term)
	if text != "ab   cd" {
		t.Fatalf("search text = %q, want soft-wrapped join", text)
	}
	want := []gridCell{
		{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0},
		{0, 1}, {1, 1},
	}
	for off := range text {
		if got, ok := idx.cellAt(text, off); !ok || got != want[off] {
			t.Errorf("cellAt(%d) = %+v ok=%v, want %+v", off, got, ok, want[off])
		}
	}
}

func TestSearchWithWideAndRegex(t *testing.T) {
	term := newSnapshotTestTerminal(t, 6, 2)
	term.Feed([]byte("界e\u0301x\r\nabc"))
	if err := term.SearchWith("界", SearchOptions{CaseSensitive: true}); err != nil {
		t.Fatal(err)
	}
	if st := term.SearchStatus(); st.Total != 1 || st.Selected != 1 {
		t.Fatalf("wide search status = %+v", st)
	}
	if len(term.find.matches) != 1 || term.find.matches[0].start != (gridCell{0, 0}) || term.find.matches[0].end != (gridCell{1, 0}) {
		t.Fatalf("wide match = %+v", term.find.matches)
	}
	if err := term.SearchWith("e\u0301x", SearchOptions{CaseSensitive: true}); err != nil {
		t.Fatal(err)
	}
	if st := term.SearchStatus(); st.Total != 1 {
		t.Fatalf("grapheme search status = %+v", st)
	}
	if err := term.SearchWith("^abc$", SearchOptions{Regex: true}); err != nil {
		t.Fatal(err)
	}
	if st := term.SearchStatus(); st.Total != 1 {
		t.Fatalf("regex row search status = %+v", st)
	}
}
