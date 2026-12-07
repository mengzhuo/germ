package vt

import "testing"

func TestGovtRenderState(t *testing.T) {
	term, err := NewTerminal(8, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.Write([]byte("A\x1b[1;31m红\x1b[0m"))
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Free()
	if err := rs.Update(term); err != nil {
		t.Fatal(err)
	}
	if cols, rows := rs.Size(); cols != 8 || rows != 2 {
		t.Fatalf("size = %dx%d", cols, rows)
	}
	rs.Rows()
	if !rs.NextRow() {
		t.Fatal("missing first row")
	}
	cells := rs.RowCells()
	if len(cells) != 8 || cells[0].Codepoint != 'A' || cells[1].Codepoint != '红' {
		t.Fatalf("cells = %+v", cells)
	}
	if cells[1].Wide != WideChar || cells[2].Wide != SpacerTail {
		t.Fatalf("wide cells = %+v", cells[1:3])
	}
	style := rs.CellStyle(1)
	if !style.Bold || style.FG.Kind != 1 || style.FG.Index != 1 {
		t.Fatalf("style = %+v", style)
	}
}

func TestGovtRenderStateCursorAndColors(t *testing.T) {
	term, err := NewTerminal(4, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetColors(RGB{1, 2, 3}, RGB{4, 5, 6}, &RGB{7, 8, 9}, nil)
	term.Write([]byte("x"))
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Free()
	if err := rs.Update(term); err != nil {
		t.Fatal(err)
	}
	colors := rs.Colors()
	if colors.Foreground != (RGB{1, 2, 3}) || colors.Background != (RGB{4, 5, 6}) || !colors.HasCursor || colors.Cursor != (RGB{7, 8, 9}) {
		t.Fatalf("colors = %+v", colors)
	}
	cursor := rs.Cursor()
	if !cursor.InView || !cursor.Visible || cursor.X != 1 || cursor.Y != 0 {
		t.Fatalf("cursor = %+v", cursor)
	}
	rs.Clean()
	if rs.Dirty() != Clean {
		t.Fatalf("dirty after clean = %v", rs.Dirty())
	}
}
