package terminal

import (
	"testing"
	"unsafe"
)

import "github.com/mengzhuo/germ/internal/terminal/internal/vt"

func TestScreenGraphemeText(t *testing.T) {
	for r := rune(' '); r <= '~'; r++ {
		if got, want := screenGraphemeText([]rune{r}), string(r); got != want {
			t.Fatalf("ASCII %d = %q, want %q", r, got, want)
		}
	}
	for _, want := range []string{"", "\x1f", "\x7f", "中", "e\u0301", "🙂"} {
		if got := screenGraphemeText([]rune(want)); got != want {
			t.Errorf("grapheme = %q, want %q", got, want)
		}
	}
}

func TestSnapshotReleasesResizeCapacity(t *testing.T) {
	term := newSnapshotTestTerminal(t, 8, 2)
	term.Feed([]byte("abcdefgh\r\nijklmnop"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if got := cap(snap.Cells); got != 16 {
		t.Fatalf("initial capacity = %d, want 16", got)
	}
	first := &snap.Cells[0]
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if &snap.Cells[0] != first {
		t.Fatal("same-size snapshot did not reuse its backing array")
	}
	term.Resize(4, 1)
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if got := cap(snap.Cells); got != 4 {
		t.Fatalf("resized capacity = %d, want 4", got)
	}
	term.Resize(5, 2)
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Cells) != 10 || cap(snap.Cells) != 10 {
		t.Fatalf("grown snapshot len/cap = %d/%d, want 10/10", len(snap.Cells), cap(snap.Cells))
	}
}

func TestSnapshotTextAndWidth(t *testing.T) {
	term := newSnapshotTestTerminal(t, 4, 1)
	term.Feed([]byte("A中e\u0301"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	wants := []string{"A", "中", " ", "e\u0301"}
	for i, want := range wants {
		if got := snap.Cells[i].Text; got != want {
			t.Errorf("cell %d text = %q, want %q", i, got, want)
		}
	}
	if !snap.Cells[1].Wide || !snap.Cells[2].Cont {
		t.Fatalf("wide flags = wide %v, cont %v", snap.Cells[1].Wide, snap.Cells[2].Cont)
	}
}

func TestSnapshotReusesGraphemeStrings(t *testing.T) {
	term := newSnapshotTestTerminal(t, 6, 1)
	term.Feed([]byte("汉🙂e\u0301"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	indices := []int{0, 2, 4}
	old := make([]string, len(indices))
	for i, x := range indices {
		old[i] = snap.Cells[x].Text
	}
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	for i, x := range indices {
		if got := snap.Cells[x].Text; got != old[i] || unsafe.StringData(got) != unsafe.StringData(old[i]) {
			t.Errorf("cell %d text was not reused", x)
		}
	}
	term.Feed([]byte("\x1b[1;1H西"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if got := snap.Cells[0].Text; got != "西" || unsafe.StringData(got) == unsafe.StringData(old[0]) {
		t.Errorf("changed cell text = %q, want a new 西 string", got)
	}
}

func TestReadLineStylesRemainRowLocal(t *testing.T) {
	term := newSnapshotTestTerminal(t, 4, 2)
	term.Feed([]byte("\x1b[38;2;1;2;3mA\x1b[38;2;4;5;6m中\r\n\x1b[38;2;7;8;9me\u0301"))
	term.rsMu.Lock()
	defer term.rsMu.Unlock()
	term.mu.Lock()
	err := term.rs.BeginUpdate(term.term)
	term.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	term.rs.Rows()
	if !term.rs.NextRow() {
		t.Fatal("no first row")
	}
	first := readLine(term.term, term.rs, 0)
	style1 := vt.Style{FG: vt.Color{Kind: 2, RGB: vt.RGB{R: 1, G: 2, B: 3}}}.SGR()
	style2 := vt.Style{FG: vt.Color{Kind: 2, RGB: vt.RGB{R: 4, G: 5, B: 6}}}.SGR()
	if want := style1 + "A" + style2 + "中\x1b[0m"; string(first.vt) != want {
		t.Fatalf("first row = %q, want %q", first.vt, want)
	}
	firstVT := string(first.vt)
	if !term.rs.NextRow() {
		t.Fatal("no second row")
	}
	second := readLine(term.term, term.rs, 1)
	style3 := vt.Style{FG: vt.Color{Kind: 2, RGB: vt.RGB{R: 7, G: 8, B: 9}}}.SGR()
	if want := style3 + "e\u0301\x1b[0m"; string(second.vt) != want {
		t.Fatalf("second row = %q, want %q", second.vt, want)
	}
	if string(first.vt) != firstVT {
		t.Fatal("second row overwrote the first row's VT bytes")
	}
}
