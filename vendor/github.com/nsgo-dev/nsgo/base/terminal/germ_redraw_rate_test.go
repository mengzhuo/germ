package terminal

import (
	"testing"
	"time"
)

// A burst of output inside the slot waits for the next one and coalesces
// later writes behind a single pending redraw.
func TestGermRedrawRateCoalescesOutput(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t, func(v *View) { v.RedrawRate = 2 })
	var start int
	app.Post(func() {
		ref.v.lastRedraw = time.Now()
		start = ref.v.rev.GetUntracked()
	})
	app.Settle()
	for range 5 {
		term.Feed([]byte("x"))
	}
	app.Settle()
	var early int
	app.Post(func() { early = ref.v.rev.GetUntracked() })
	app.Settle()
	if early != start {
		t.Fatalf("redraw happened inside the 2 Hz slot: rev %d -> %d", start, early)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		var now int
		app.Post(func() { now = ref.v.rev.GetUntracked() })
		app.Settle()
		if now > start {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the delayed redraw never ran")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
