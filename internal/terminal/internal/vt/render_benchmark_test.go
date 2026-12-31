package vt

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkRenderStateRowCells(b *testing.B) {
	const cols, rows = 120, 40
	term, err := NewTerminal(cols, rows, Effects{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(term.Free)
	var input strings.Builder
	for y := range rows {
		fmt.Fprintf(&input, "\x1b[%d;1H\x1b[38;2;1;2;3m%s", y+1, strings.Repeat("x", cols))
	}
	term.Write([]byte(input.String()))
	rs, err := NewRenderState()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(rs.Free)
	capture := func() {
		if err := rs.BeginUpdate(term); err != nil {
			b.Fatal(err)
		}
		rs.Rows()
		for rs.NextRow() {
			if got := len(rs.RowCells()); got != cols {
				b.Fatalf("row cells = %d, want %d", got, cols)
			}
		}
	}
	for range 2 {
		capture()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		capture()
	}
}
