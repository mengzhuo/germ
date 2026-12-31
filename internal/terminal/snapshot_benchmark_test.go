package terminal

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

type snapshotBenchmarkConn struct {
	*io.PipeReader
	w *io.PipeWriter
}

func (c *snapshotBenchmarkConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *snapshotBenchmarkConn) Close() error {
	_ = c.w.Close()
	return c.PipeReader.Close()
}

func newSnapshotTestTerminal(tb testing.TB, cols, rows int) *Terminal {
	tb.Helper()
	r, w := io.Pipe()
	term, err := New(Options{Conn: &snapshotBenchmarkConn{PipeReader: r, w: w}})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = term.Close() })
	term.Resize(cols, rows)
	return term
}

func BenchmarkTerminalSnapshot(b *testing.B) {
	for _, uniqueStyles := range []bool{false, true} {
		name := "SharedStyle"
		if uniqueStyles {
			name = "UniqueStyles"
		}
		b.Run(name, func(b *testing.B) {
			const cols, rows = 120, 40
			term := newSnapshotTestTerminal(b, cols, rows)
			var input strings.Builder
			for y := range rows {
				fmt.Fprintf(&input, "\x1b[%d;1H", y+1)
				for x := range cols {
					if uniqueStyles {
						fmt.Fprintf(&input, "\x1b[38;2;%d;%d;%dm", (x*37+y*11)%256, (x*17+y*29)%256, (x*13+y*7)%256)
					} else if x == 0 {
						input.WriteString("\x1b[38;2;40;180;240m")
					}
					input.WriteByte(byte('A' + (x+y)%26))
				}
			}
			term.Feed([]byte(input.String()))
			var snap ScreenSnapshot
			if err := term.Snapshot(&snap); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := term.Snapshot(&snap); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkTerminalSnapshotGraphemes(b *testing.B) {
	for _, tc := range []struct {
		name string
		text string
		wide bool
	}{
		{name: "CJK", text: "汉", wide: true},
		{name: "Emoji", text: "🙂", wide: true},
		{name: "Combining", text: "e\u0301"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			const cols, rows = 120, 40
			term := newSnapshotTestTerminal(b, cols, rows)
			var input strings.Builder
			for y := range rows {
				for x := 0; x < cols; {
					fmt.Fprintf(&input, "\x1b[%d;%dH", y+1, x+1)
					input.WriteString(tc.text)
					if tc.wide {
						x += 2
					} else {
						x++
					}
				}
			}
			term.Feed([]byte(input.String()))
			var snap ScreenSnapshot
			for range 2 {
				if err := term.Snapshot(&snap); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if err := term.Snapshot(&snap); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
