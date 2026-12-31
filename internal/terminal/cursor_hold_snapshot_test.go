package terminal

import "testing"

func TestSnapshotCursorHoldKeepsShownPosition(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	term.Feed([]byte("hello"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if !snap.CursorVisible || snap.CursorX != 5 || snap.CursorY != 0 {
		t.Fatalf("initial cursor = (%d,%d) visible=%v", snap.CursorX, snap.CursorY, snap.CursorVisible)
	}

	// A synchronized frame that toggles cursor visibility arms cursor hold.
	term.Feed([]byte("\x1b[?2026h\x1b[?25l\x1b[?25h\x1b[?2026l"))
	term.mu.Lock()
	held := term.cursorHold
	term.mu.Unlock()
	if !held {
		t.Fatal("synchronized cursor toggle did not arm cursor hold")
	}
	// ConPTY's split-off move arrives; while held, Snapshot must not draw there.
	term.Feed([]byte("\x1b[20;30H"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.CursorX != 5 || snap.CursorY != 0 || !snap.CursorVisible {
		t.Fatalf("held cursor = (%d,%d) visible=%v, want stable (5,0)", snap.CursorX, snap.CursorY, snap.CursorVisible)
	}
	// A real cursor-visibility change releases hold and adopts the new cell.
	term.Feed([]byte("\x1b[?25l\x1b[?25h"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.CursorX != 29 || snap.CursorY != 19 || !snap.CursorVisible {
		t.Fatalf("released cursor = (%d,%d) visible=%v, want (29,19)", snap.CursorX, snap.CursorY, snap.CursorVisible)
	}
}

func TestSnapshotCursorHoldWithoutStableCursorIsHidden(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	term.Feed([]byte("\x1b[?2026h\x1b[?25l\x1b[?25h\x1b[?2026l"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.CursorVisible {
		t.Fatal("held cursor was shown without a stable previous position")
	}
}

func TestSnapshotCursorHoldCoversSynchronizedCursorMove(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	term.Feed([]byte("hello"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	// btop-style synchronized frame: cursor moves to redraw status data but
	// visibility never toggles. It must still keep the stable input cursor.
	term.Feed([]byte("\x1b[?2026h\x1b[10;20H\x1b[?2026l"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if !snap.CursorVisible || snap.CursorX != 5 || snap.CursorY != 0 {
		t.Fatalf("cursor = (%d,%d) visible=%v, want stable (5,0)", snap.CursorX, snap.CursorY, snap.CursorVisible)
	}
	// A following write that changes visibility releases the hold.
	term.Feed([]byte("\x1b[?25l\x1b[?25h"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.CursorX != 19 || snap.CursorY != 9 || !snap.CursorVisible {
		t.Fatalf("released cursor = (%d,%d) visible=%v, want (19,9)", snap.CursorX, snap.CursorY, snap.CursorVisible)
	}
}

func TestSnapshotCursorHoldSynchronizedMoveAcrossWrites(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	term.Feed([]byte("hello"))
	var snap ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	term.Feed([]byte("\x1b[?2026h"))
	term.Feed([]byte("\x1b[12;30H"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.CursorX != 5 || snap.CursorY != 0 {
		t.Fatalf("held cursor = (%d,%d), want (5,0)", snap.CursorX, snap.CursorY)
	}
	term.Feed([]byte("\x1b[?2026l"))
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.CursorX != 5 || snap.CursorY != 0 {
		t.Fatalf("held cursor after sync end = (%d,%d), want (5,0)", snap.CursorX, snap.CursorY)
	}
}
