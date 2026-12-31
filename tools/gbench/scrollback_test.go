package gbench

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/mengzhuo/govt"
)

type scrollbackFixture struct {
	name  string
	line  string
	bytes int
	cjk   bool
}

func richScrollbackLine() string {
	var b strings.Builder
	for i := range 12 {
		fmt.Fprintf(&b, "\x1b[38;5;%dm\x1b[48;5;%dm%s", 16+i, 32+i, strings.Repeat("x", 10))
	}
	b.WriteString("\x1b[0m\r\n")
	return b.String()
}

var scrollbackFixtures = []scrollbackFixture{
	{name: "short-ascii", line: "x\r\n", bytes: 2},
	{name: "full-ascii", line: strings.Repeat("x", 120) + "\r\n", bytes: 121},
	{name: "rich", line: richScrollbackLine(), bytes: 121},
	{name: "cjk", line: strings.Repeat("界", 60) + "\r\n", bytes: 181, cjk: true},
}

func newScrollbackTerminal(rows int) *govt.Terminal {
	term := govt.New(govt.Options{Cols: 120, Rows: 40, MaxScrollback: rows})
	_, _ = term.Write(bytes.Repeat([]byte("\r\n"), 39))
	return term
}

func checkScrollbackRows(tb testing.TB, term *govt.Terminal, fixture scrollbackFixture, n int) {
	tb.Helper()
	if got := term.ScrollbackLen(); got != n {
		tb.Fatalf("scrollback rows = %d, want %d", got, n)
	}
	row := term.HistoryRowRef(0)
	if len(row.Cells) != 120 || row.Wrapped {
		tb.Fatalf("unexpected physical row: cells=%d wrapped=%v", len(row.Cells), row.Wrapped)
	}
}

func BenchmarkScrollbackColdFill(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		for _, fixture := range scrollbackFixtures {
			b.Run(fmt.Sprintf("%s/%d", fixture.name, n), func(b *testing.B) {
				data := []byte(strings.Repeat(fixture.line, n))
				term := newScrollbackTerminal(n)
				b.SetBytes(int64(len(data)))
				b.ReportAllocs()
				for b.Loop() {
					_, _ = term.Write(data)
					checkScrollbackRows(b, term, fixture, n)
					term.ReleaseScrollback()
				}
			})
		}
	}
}

func TestScrollbackRetained(t *testing.T) {
	for _, n := range []int{1000, 10000} {
		for _, fixture := range scrollbackFixtures {
			t.Run(fmt.Sprintf("%s/%d", fixture.name, n), func(t *testing.T) {
				data := []byte(strings.Repeat(fixture.line, n))
				term := newScrollbackTerminal(n)
				_, _ = term.Write(data)
				checkScrollbackRows(t, term, fixture, n)
				full := heapAllocForScrollbackTest()
				term.ReleaseScrollback()
				released := heapAllocForScrollbackTest()
				t.Logf("retained after GC = %.3f MiB", float64(full-released)/(1<<20))
			})
		}
	}
}

func heapAllocForScrollbackTest() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
