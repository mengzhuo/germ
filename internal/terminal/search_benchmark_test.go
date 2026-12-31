package terminal

import (
	"strings"
	"testing"
)

func BenchmarkBuildSearchBuffer(b *testing.B) {
	for _, tc := range []struct {
		name string
		data string
		rows int
	}{
		{"ascii", strings.Repeat(strings.Repeat("x", 120)+"\r\n", 2000), 3000},
		{"cjk", strings.Repeat(strings.Repeat("界", 60)+"\r\n", 1000), 2000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			term := newTextBenchmarkTerminal(b, tc.rows)
			term.Feed([]byte(tc.data))
			if text, _ := buildSearchBuffer(term.term); len(text) == 0 {
				b.Fatal("empty search text")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if text, _ := buildSearchBuffer(term.term); len(text) == 0 {
					b.Fatal("empty search text")
				}
			}
		})
	}
}
