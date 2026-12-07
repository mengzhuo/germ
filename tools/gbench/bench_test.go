// Package gbench measures the emulator's throughput, the number
// docs/performance.md quotes. Run it with:
//
//	go test ./tools/gbench -bench . -benchtime 2s -count 3
package gbench

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mengzhuo/govt"
)

// colourLine is one coloured line of command output.
const colourLine = "\x1b[32mok\x1b[0m  \x1b[1;34mTestSomething\x1b[0m  \x1b[90m(0.02s)\x1b[0m\n"

const cellBytes = 56

func payload(lines int) []byte {
	var b strings.Builder
	b.Grow(lines * len(colourLine))
	for i := 0; i < lines; i++ {
		b.WriteString(colourLine)
	}
	return []byte(b.String())
}

// scrollbackRows is the adapter's byte-budget conversion (see
// vendor/github.com/nsgo-dev/nsgo/base/terminal/internal/vt).
func scrollbackRows(bytes, cols int) int {
	return max(bytes/(cols*cellBytes), 1)
}

// BenchmarkColouredOutput is the shape of "go test ./..." or "ls --color":
// parse, style and scroll 4000 lines through a 16 MiB budget at 120 columns.
func BenchmarkColouredOutput(b *testing.B) {
	data := payload(4000)
	term := govt.New(govt.Options{Cols: 120, Rows: 40, MaxScrollback: scrollbackRows(16<<20, 120)})
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = term.Write(data)
		_ = term.TakeResponses()
	}
}

// BenchmarkErase isolates whole-row erasures, the path govt 0.5.1 gave an
// AVX2 kernel; it should allocate nothing.
func BenchmarkErase(b *testing.B) {
	unit := []byte("\x1b[2K\x1b[1A")
	data := make([]byte, 0, len(unit)*4000)
	for i := 0; i < 4000; i++ {
		data = append(data, unit...)
	}
	term := govt.New(govt.Options{Cols: 120, Rows: 40, MaxScrollback: 2000})
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = term.Write(data)
		_ = term.TakeResponses()
	}
}

// BenchmarkRowCaps sweeps the scrollback cap. Before the local govt patch the
// per-scroll shift was O(rows), so these cases fell from 22 MB/s to 0.08 MB/s
// as the cap grew; after it they stay flat.
func BenchmarkRowCaps(b *testing.B) {
	data := payload(4000)
	for _, cap := range []int{1000, 5000, 20000, 80000} {
		cap := cap
		b.Run(fmt.Sprintf("cap-%d", cap), func(b *testing.B) {
			term := govt.New(govt.Options{Cols: 120, Rows: 40, MaxScrollback: cap})
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = term.Write(data)
				_ = term.TakeResponses()
			}
		})
	}
}

// BenchmarkScroll caps the history at 80k rows, where the unpatched shift was
// quadratic, to keep the regression visible: it must stay near the 2k case.
func BenchmarkScroll(b *testing.B) {
	data := payload(4000)
	term := govt.New(govt.Options{Cols: 120, Rows: 40, MaxScrollback: 80000})
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = term.Write(data)
		_ = term.TakeResponses()
	}
}
