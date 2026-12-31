package vt

import "testing"

func TestRenderStateCellWideWithoutRowCells(t *testing.T) {
	term, err := NewTerminal(4, 1, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	term.Write([]byte("\x1b[31mA中B"))
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rs.Free)
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no row")
	}
	wants := []Wide{Narrow, WideChar, SpacerTail, Narrow}
	for x, want := range wants {
		if got := rs.CellWide(x); got != want {
			t.Errorf("cell %d width = %v, want %v", x, got, want)
		}
	}
	if got := string(rs.CellGraphemes(1, nil)); got != "中" {
		t.Errorf("wide grapheme = %q, want 中", got)
	}
	if got := rs.CellStyle(0).FG; got.Kind != 1 || got.Index != 1 {
		t.Errorf("first-cell foreground = %+v, want palette 1", got)
	}
	if rs.cells != nil {
		t.Fatal("direct cell access allocated converted cells")
	}
	if rs.styleIDs != nil {
		t.Fatal("direct cell access initialized style interning")
	}
}

func TestRenderStateStyleIDsScopedToRow(t *testing.T) {
	term, err := NewTerminal(3, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rs.Free)
	term.Write([]byte("\x1b[38;2;1;2;3mA\x1b[38;2;4;5;6mB\r\n\x1b[38;2;7;8;9mC"))
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no first row")
	}
	rs.RowCells()
	if got := len(rs.styleIDs); got != 2 {
		t.Fatalf("first-row styles = %d, want 2", got)
	}
	if !rs.NextRow() {
		t.Fatal("no second row")
	}
	cells := rs.RowCells()
	if got := len(rs.styleIDs); got != 1 {
		t.Fatalf("second-row styles = %d, want 1", got)
	}
	if cells[0].Style != 1 {
		t.Fatalf("second-row first style ID = %d, want 1", cells[0].Style)
	}
	term.Write([]byte("\x1b[0m\x1b[2J\x1b[H\x1b[38;2;10;11;12mD"))
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no updated row")
	}
	rs.RowCells()
	if got := len(rs.styleIDs); got != 1 {
		t.Fatalf("updated-frame styles = %d, want 1", got)
	}
}

func TestRenderStateDirectCellsAcrossRowsAndFrames(t *testing.T) {
	term, err := NewTerminal(4, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rs.Free)
	term.Write([]byte("\x1b[31mA\x1b[32m中\r\n\x1b[34mB\x1b[35me\u0301"))
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no first row")
	}
	if got := string(rs.CellGraphemes(0, nil)); got != "A" {
		t.Fatalf("first-row text = %q, want A", got)
	}
	if got := rs.CellStyle(0).FG; got.Kind != 1 || got.Index != 1 {
		t.Fatalf("first-row style = %+v, want palette 1", got)
	}
	if rs.CellWide(1) != WideChar || rs.CellWide(2) != SpacerTail {
		t.Fatal("first-row wide cells not preserved")
	}
	if !rs.NextRow() {
		t.Fatal("no second row")
	}
	if got := string(rs.CellGraphemes(1, nil)); got != "e\u0301" {
		t.Fatalf("second-row grapheme = %q, want combining e", got)
	}
	if got := rs.CellStyle(1).FG; got.Kind != 1 || got.Index != 5 {
		t.Fatalf("second-row style = %+v, want palette 5", got)
	}
	term.Write([]byte("\x1b[0m\x1b[2J\x1b[H\x1b[36mZ\r\n\x1b[33mQ"))
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no updated first row")
	}
	if got := string(rs.CellGraphemes(0, nil)); got != "Z" {
		t.Fatalf("updated first-row text = %q, want Z", got)
	}
	if !rs.NextRow() {
		t.Fatal("no updated second row")
	}
	if got := string(rs.CellGraphemes(0, nil)); got != "Q" {
		t.Fatalf("updated second-row text = %q, want Q", got)
	}
	if got := rs.CellStyle(0).FG; got.Kind != 1 || got.Index != 3 {
		t.Fatalf("updated second-row style = %+v, want palette 3", got)
	}
	if rs.cells != nil || rs.styleIDs != nil {
		t.Fatal("direct multi-frame access initialized converted cells or style interning")
	}
}

func TestRenderStateRowCellsReusesScratch(t *testing.T) {
	term, err := NewTerminal(3, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	term.Write([]byte("A\r\nB"))
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rs.Free)
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no first row")
	}
	first := rs.RowCells()
	ptr := &first[0]
	if !rs.NextRow() {
		t.Fatal("no second row")
	}
	second := rs.RowCells()
	if &second[0] != ptr {
		t.Fatal("row scratch was not reused")
	}
	if second[0].Codepoint != 'B' {
		t.Fatalf("second row codepoint = %q, want B", second[0].Codepoint)
	}
	if err := rs.BeginUpdate(term); err != nil {
		t.Fatal(err)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("no row in second frame")
	}
	third := rs.RowCells()
	if &third[0] != ptr {
		t.Fatal("frame scratch was not reused")
	}
}
