package terminal

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal/internal/vt"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// paintedCursor is the cursor the terminal view last drew. It is the state
// a viewer sees, not the emulator state the program asked for.
func paintedCursor(t *testing.T, app *nsgotest.App, v *view) vt.Cursor {
	t.Helper()
	var got vt.Cursor
	app.Post(func() { got = v.cursor.GetUntracked() })
	app.Settle()
	return got
}

// TestGermSynchronizedCursorWaitsForRestore is the regression test for the
// cursor flashing between the status row and the input row under full-screen
// programs on Windows. Such a program can end a synchronized frame with the
// cursor shown at the cell its last diff touched, then hide, move and show it
// again in the next write. ConPTY splits those writes, so drawing each frame
// as it arrives puts the cursor on the status row for a frame or two.
func TestGermSynchronizedCursorWaitsForRestore(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	term.Feed([]byte("\x1b[5;3H\x1b[?25h"))
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 2 || got.Y != 4 {
		t.Fatalf("settled cursor = %+v, want visible at 2,4", got)
	}

	// A synchronized frame that leaves the cursor where it is needs no hold.
	term.Feed([]byte("\x1b[?2026h\x1b[7;4H\x1b[?2026l"))
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 3 || got.Y != 6 {
		t.Fatalf("untoggled synchronized frame left the cursor at %d,%d, want 3,6", got.X, got.Y)
	}

	// The pipe may split even a frame's cursor show and its end marker into
	// separate writes, so the toggle has to be remembered across them.
	term.Feed([]byte("\x1b[?2026h\x1b[?25l\x1b[4;20Hstatus"))
	term.Feed([]byte("\x1b[?25h"))
	term.Feed([]byte("\x1b[?2026l"))
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 3 || got.Y != 6 {
		t.Fatalf("synchronized frame moved the cursor to %d,%d, want it at 3,6", got.X, got.Y)
	}

	term.Feed([]byte("\x1b[?25l\x1b[6;4H\x1b[?25h"))
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 3 || got.Y != 5 {
		t.Fatalf("restored cursor = %+v, want visible at 3,5", got)
	}

	// Without the restore, the frame that ended with its cursor shown still
	// gets it after the settle window rather than never.
	term.Feed([]byte("\x1b[?2026h\x1b[?25l\x1b[4;20Hstatus\x1b[?25h\x1b[?2026l"))
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 3 || got.Y != 5 {
		t.Fatalf("held cursor was painted at %d,%d, want it kept at 3,5", got.X, got.Y)
	}
	// A later write that does not touch the cursor must not release the
	// hold and show the settled cursor at the stale cell.
	term.Feed([]byte("\x1b[?2004h"))
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 3 || got.Y != 5 {
		t.Fatalf("unrelated write released the held cursor to %d,%d, want 3,5", got.X, got.Y)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		term.mu.Lock()
		holding := term.cursorHold
		term.mu.Unlock()
		if !holding {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the cursor stayed held past its settle window")
		}
		time.Sleep(time.Millisecond)
	}
	app.Settle()
	if got := paintedCursor(t, app, ref.v); !got.Visible || got.X != 25 || got.Y != 3 {
		t.Fatalf("settled cursor = %+v, want visible at 25,3", got)
	}
}
