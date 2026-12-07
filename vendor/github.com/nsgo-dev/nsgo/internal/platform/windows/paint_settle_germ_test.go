package windows

import (
	"testing"
	"time"
)

// TestPaintSettled checks the burst coalescing: a change waits out its
// settle window, but never delays the frame past the cap.
func TestPaintSettled(t *testing.T) {
	now := time.Now()
	if !paintSettled(time.Time{}, now, now) {
		t.Fatal("an idle window did not settle")
	}
	if !paintSettled(now.Add(-paintSettle-time.Millisecond), now, now) {
		t.Fatal("a change older than the settle window did not settle")
	}
	if paintSettled(now.Add(-time.Millisecond), now.Add(-paintSettleMax+time.Millisecond), now) {
		t.Fatal("a fresh change drew before the burst finished")
	}
	if !paintSettled(now.Add(-time.Millisecond), now.Add(-paintSettleMax-time.Millisecond), now) {
		t.Fatal("a window that waited the cap did not draw")
	}
}
