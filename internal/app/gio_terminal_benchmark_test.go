package app

import (
	"testing"

	"github.com/mengzhuo/germ/internal/terminal"
)

func BenchmarkGioCellRun(b *testing.B) {
	row := make([]terminal.ScreenCell, 120)
	for i := range row {
		row[i].Text = "x"
	}
	b.ReportAllocs()
	for b.Loop() {
		end, text := gioCellRun(row, 0)
		if end != len(row) || len(text) != len(row) {
			b.Fatalf("run = (%d, %d), want (%d, %d)", end, len(text), len(row), len(row))
		}
	}
}
