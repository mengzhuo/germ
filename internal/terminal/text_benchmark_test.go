package terminal

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func newTextBenchmarkTerminal(b *testing.B, scrollback int) *Terminal {
	b.Helper()
	r, w := io.Pipe()
	term, err := New(Options{Conn: &snapshotBenchmarkConn{PipeReader: r, w: w}, ScrollbackRows: scrollback})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = term.Close() })
	term.Resize(120, 40)
	return term
}

func BenchmarkTerminalText(b *testing.B) {
	for _, tc := range []struct {
		name string
		rows int
		data func() []byte
	}{
		{"SoftWrapped2000", 3000, func() []byte { return bytes.Repeat([]byte("x"), 120*2000) }},
		{"Lines2000", 3000, func() []byte { return []byte(strings.Repeat("x\r\n", 2000)) }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			term := newTextBenchmarkTerminal(b, tc.rows)
			term.Feed(tc.data())
			if got := term.Text(); len(got) == 0 {
				b.Fatal("empty baseline text")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if got := term.Text(); len(got) == 0 {
					b.Fatal("empty text")
				}
			}
		})
	}
}
