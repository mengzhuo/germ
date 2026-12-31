package terminal

import (
	"testing"
	"time"
)

func cursorHoldDrawChannel(term *Terminal) chan struct{} {
	draws := make(chan struct{}, 4)
	draw := func() {
		select {
		case draws <- struct{}{}:
		default:
		}
	}
	term.draw.Store(&draw)
	return draws
}

func TestCursorHoldTimerReuseAndStaleCallback(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	draws := cursorHoldDrawChannel(term)
	term.mu.Lock()
	term.holdCursorLocked()
	first := term.cursorHoldTimer
	term.holdCursorLocked()
	second := term.cursorHoldTimer
	if first == nil || first != second {
		t.Fatal("cursor-hold timer was not reused")
	}
	second.Stop()
	term.cursorHoldDeadline = time.Now().Add(time.Hour)
	term.mu.Unlock()
	term.expireCursorHold()
	term.mu.Lock()
	if !term.cursorHold {
		t.Fatal("stale callback cleared a future hold")
	}
	term.cursorHoldDeadline = time.Now().Add(-time.Second)
	term.mu.Unlock()
	term.expireCursorHold()
	select {
	case <-draws:
	default:
		t.Fatal("expired hold did not redraw")
	}
	term.mu.Lock()
	if term.cursorHold {
		t.Fatal("expired hold remains armed")
	}
	term.holdCursorLocked()
	if term.cursorHoldTimer != first {
		t.Fatal("expired timer was not reused")
	}
	term.clearCursorHoldLocked()
	term.mu.Unlock()
	term.expireCursorHold()
	select {
	case <-draws:
		t.Fatal("cleared hold redrew")
	default:
	}
}

func TestCursorHoldTimerExpires(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	draws := cursorHoldDrawChannel(term)
	term.mu.Lock()
	term.holdCursorLocked()
	term.mu.Unlock()
	select {
	case <-draws:
	case <-time.After(time.Second):
		t.Fatal("cursor hold did not expire")
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.cursorHold {
		t.Fatal("cursor hold remains after its deadline")
	}
}

func TestCursorHoldCloseDisallowsRearm(t *testing.T) {
	term := newSnapshotTestTerminal(t, 80, 24)
	term.mu.Lock()
	term.holdCursorLocked()
	term.mu.Unlock()
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.cursorHoldTimer != nil {
		t.Fatal("close retained the cursor-hold timer")
	}
	term.holdCursorLocked()
	if term.cursorHold || term.cursorHoldTimer != nil {
		t.Fatal("closed terminal re-armed cursor hold")
	}
}
