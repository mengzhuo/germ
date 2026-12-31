//go:build uipreview

package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestGioRowCacheIncremental(t *testing.T) {
	st, r, hw := previewState(t, 1180, 760, false)
	previewFrames(t, st, r, hw, 1180, 760, 4, time.Unix(1000, 0))
	if st.snap.Rows < 2 {
		t.Fatalf("snapshot rows = %d", st.snap.Rows)
	}
	builds, reuses := st.rowBuilds, st.rowReuses
	previewFrames(t, st, r, hw, 1180, 760, 2, time.Unix(1001, 0))
	if got := st.rowBuilds - builds; got != 0 {
		t.Fatalf("unchanged frames rebuilt %d rows, want 0", got)
	}
	if got := st.rowReuses - reuses; got != uint64(2*st.snap.Rows) {
		t.Fatalf("unchanged frames reused %d rows, want %d", got, 2*st.snap.Rows)
	}

	term := st.activeTerminal()
	term.Feed([]byte("\x1b[1;1H"))
	builds = st.rowBuilds
	previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(1002, 0))
	if got := st.rowBuilds - builds; got != 0 {
		t.Fatalf("cursor move rebuilt %d rows, want 0", got)
	}
	term.Feed([]byte("X"))
	builds = st.rowBuilds
	previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(1002, 500))
	if got := st.rowBuilds - builds; got != 1 {
		t.Fatalf("one changed row rebuilt %d rows, want 1", got)
	}

	var b strings.Builder
	for i := range 120 {
		fmt.Fprintf(&b, "scroll line %03d\r\n", i)
	}
	term.Feed([]byte(b.String()))
	previewFrames(t, st, r, hw, 1180, 760, 2, time.Unix(1003, 0))
	term.ScrollByLines(1)
	builds = st.rowBuilds
	previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(1004, 0))
	if got := st.rowBuilds - builds; got > 1 {
		t.Fatalf("one-line scroll rebuilt %d rows, want at most the one new row", got)
	}
}

func TestGioRowCacheIndexStaysConsistent(t *testing.T) {
	st, r, hw := previewState(t, 1180, 760, false)
	previewFrames(t, st, r, hw, 1180, 760, 4, time.Unix(2500, 0))
	term := st.activeTerminal()
	for i := range 20 {
		term.Feed([]byte(fmt.Sprintf("index row %03d\r\n", i)))
		previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(2501, 0).Add(time.Duration(i)*16*time.Millisecond))
		for _, entry := range st.rowRing {
			if entry == nil || !entry.valid {
				continue
			}
			if got := st.rowIndex[entry.key]; got != entry {
				t.Fatalf("ring entry key %+v is indexed as %p, want %p", entry.key, got, entry)
			}
		}
	}
	st.invalidateGioRows()
	if len(st.rowRing) != 0 || len(st.rowIndex) != 0 {
		t.Fatalf("after invalidate: ring=%d index=%d, want 0, 0", len(st.rowRing), len(st.rowIndex))
	}
	previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(2600, 0))
	if len(st.rowRing) == 0 || len(st.rowIndex) == 0 {
		t.Fatalf("after rebuild: ring=%d index=%d, want both non-empty", len(st.rowRing), len(st.rowIndex))
	}
}
func TestGioTerminalOutputWakesWindow(t *testing.T) {
	st, r, hw := previewState(t, 1180, 760, false)
	st.a.cfg.CursorBlink = true
	wakes := 0
	st.wake = func() { wakes++ }
	previewFrames(t, st, r, hw, 1180, 760, 4, time.Unix(2000, 0))
	if !st.cursorBlinkActive {
		t.Fatal("visible blinking cursor did not arm the blink wakeup")
	}
	wakes = 0
	st.activeTerminal().Feed([]byte("x"))
	if wakes == 0 {
		t.Fatal("terminal output did not wake the window")
	}
}

func TestGioRowRingStaysBounded(t *testing.T) {
	st, r, hw := previewState(t, 1180, 760, false)
	previewFrames(t, st, r, hw, 1180, 760, 4, time.Unix(3000, 0))
	if len(st.rowRing) == 0 {
		t.Fatal("row ring was not created")
	}
	ringLen := len(st.rowRing)
	term := st.activeTerminal()
	for i := range 80 {
		term.Feed([]byte(fmt.Sprintf("ring row %03d\r\n", i)))
		previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(3001, 0).Add(time.Duration(i)*16*time.Millisecond))
		if got := len(st.rowRing); got != ringLen {
			t.Fatalf("frame %d: ring length = %d, want fixed %d", i, got, ringLen)
		}
	}
}
