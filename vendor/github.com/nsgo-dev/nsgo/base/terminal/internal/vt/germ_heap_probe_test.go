package vt

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// heapNow reads the live heap after a collection, in KiB.
func heapNow() (uint64, uint64) {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc / 1024, ms.HeapObjects
}

// tuiFrame is one redraw of a full-screen TUI as opencode draws them: the
// alternate screen, cursor addressing, truecolor runs and a status line
// whose colours change with every frame.
func tuiFrame(cols, rows, n int) []byte {
	var b strings.Builder
	b.WriteString("\x1b[?1049h\x1b[?25l")
	b.WriteString("\x1b[H")
	for y := 0; y < rows-1; y++ {
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm", (n*7+y*13)%256, (y*29)%256, (n*11)%256)
		b.WriteString(strings.Repeat("x", cols-1))
		b.WriteString("\x1b[0m")
		b.WriteString("\r\n")
	}
	b.WriteString("\x1b[48;2;20;30;40m\x1b[38;2;230;240;250m")
	fmt.Fprintf(&b, "%-*s", cols, fmt.Sprintf("frame %d", n))
	b.WriteString("\x1b[0m")
	return []byte(b.String())
}

// TestGermHeapTUIFrames samples the heap while a TUI redraws. The style
// table grows with every colour never seen before, so a TUI that changes
// colours each frame shows it.
func TestGermHeapTUIFrames(t *testing.T) {
	term, err := NewTerminal(120, 40, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Free()
	term.SetScrollbackRows(10000)

	base, objects := heapNow()
	t.Logf("base %7d KiB, %d objects", base, objects)
	for i := 1; i <= 2000; i++ {
		term.Write(tuiFrame(120, 40, i))
		if err := rs.Update(term); err != nil {
			t.Fatal(err)
		}
		if i%500 == 0 {
			heap, objs := heapNow()
			t.Logf("frame %4d heap %7d KiB (+%6d), objects %d, styles %d", i, heap, int64(heap)-int64(base), objs, len(rs.styleIDs))
		}
	}
}

// TestGermHeapScrollback samples the heap while coloured lines scroll
// through a 10000-row scrollback, and after it is cleared.
func TestGermHeapScrollback(t *testing.T) {
	term, err := NewTerminal(120, 40, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollbackRows(10000)
	line := []byte("\x1b[32mok\x1b[0m  \x1b[1;34mthing\x1b[0m  \x1b[90m0.02s\x1b[0m\r\n")

	base, _ := heapNow()
	t.Logf("base %7d KiB", base)
	for i := 1; i <= 30000; i++ {
		term.Write(line)
		if i%2000 == 0 {
			heap, _ := heapNow()
			t.Logf("line %6d heap %7d KiB (+%6d)", i, heap, int64(heap)-int64(base))
		}
	}
	term.SetScrollbackRows(0)
	heap, _ := heapNow()
	t.Logf("cleared heap %7d KiB (+%6d)", heap, int64(heap)-int64(base))
}

// TestGermHeapMainScreenFrames is the same TUI without the alternate screen:
// every redraw scrolls the previous one into the scrollback, which grows to
// its cap and drops when the program clears the history.
func TestGermHeapMainScreenFrames(t *testing.T) {
	term, err := NewTerminal(120, 40, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollbackRows(10000)
	base, _ := heapNow()
	t.Logf("base %7d KiB", base)
	for i := 1; i <= 600; i++ {
		frame := tuiFrame(120, 40, i)
		term.Write(frame[bytes.Index(frame, []byte("\x1b[H")):])
		if i%200 == 0 {
			heap, _ := heapNow()
			t.Logf("frame %4d heap %7d KiB (+%6d)", i, heap, int64(heap)-int64(base))
		}
	}
	term.Write([]byte("\x1b[3J"))
	heap, _ := heapNow()
	t.Logf("after clearing history heap %7d KiB (+%6d)", heap, int64(heap)-int64(base))
}

// TestGermHeapClearHistory is what a program that clears its history does:
// the ring is released rather than zeroed and reused, so the heap falls and
// refills.
func TestGermHeapClearHistory(t *testing.T) {
	term, err := NewTerminal(120, 40, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollbackRows(10000)
	line := []byte("\x1b[32mok\x1b[0m  \x1b[1;34mthing\x1b[0m  \x1b[90m0.02s\x1b[0m\r\n")
	fill := func(n int) {
		for i := 0; i < n; i++ {
			term.Write(line)
		}
	}
	base, _ := heapNow()
	fill(12000)
	full, _ := heapNow()
	t.Logf("full %7d KiB (+%6d)", full, int64(full)-int64(base))
	term.Write([]byte("\x1b[3J"))
	afterClear, _ := heapNow()
	t.Logf("after ESC[3J %7d KiB (+%6d)", afterClear, int64(afterClear)-int64(base))
	fill(12000)
	afterRefill, _ := heapNow()
	t.Logf("refilled %7d KiB (+%6d)", afterRefill, int64(afterRefill)-int64(base))
}

// TestGermHeapClearPaths compares the ClearHistory API with the ESC[3J
// sequence a program sends: v0.6.2 keeps the ring for the first only.
func TestGermHeapClearPaths(t *testing.T) {
	term, err := NewTerminal(120, 40, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollbackRows(10000)
	line := []byte("\x1b[32mok\x1b[0m  \x1b[1;34mthing\x1b[0m  \x1b[90m0.02s\x1b[0m\r\n")
	fill := func(n int) {
		for i := 0; i < n; i++ {
			term.Write(line)
		}
	}
	base, _ := heapNow()

	fill(12000)
	full, _ := heapNow()
	t.Logf("full %7d KiB (+%6d)", full, int64(full)-int64(base))
	term.core.ClearHistory()
	apiClear, _ := heapNow()
	t.Logf("after ClearHistory() %7d KiB (+%6d)", apiClear, int64(apiClear)-int64(base))
	fill(12000)
	afterRefill, _ := heapNow()
	t.Logf("refilled %7d KiB (+%6d)", afterRefill, int64(afterRefill)-int64(base))

	term.Write([]byte("\x1b[3J"))
	escClear, _ := heapNow()
	t.Logf("after ESC[3J %7d KiB (+%6d)", escClear, int64(escClear)-int64(base))
}
