package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
)

// gioMouseFrame is the draw half of a Gio frame; it keeps the terminal
// geometry and pointerTag fresh so synthetic pointer events are routed the
// same way as in the window.
func gioMouseFrame(st *gioState, r *input.Router, now time.Time) {
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(480, 240)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now}
	st.handlePointers(gtx)
	st.drawTerminal(gtx, 0)
	r.Frame(gtx.Ops)
	gtx.Ops.Reset()
}

func TestGioMouseButtonsReachCapturingTUI(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	term := st.activeTerminal()
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h"))
	if !term.MouseCaptured() {
		t.Fatal("test setup: terminal did not enter mouse button mode")
	}
	now := time.Unix(20, 0)
	for range 3 {
		gioMouseFrame(st, r, now)
	}
	if st.cellW <= 0 || st.cellH <= 0 || st.snap.Cols < 3 || st.snap.Rows < 2 {
		t.Fatalf("test setup: grid %dx%d cells %vx%v", st.snap.Cols, st.snap.Rows, st.cellW, st.cellH)
	}
	pos := f32.Pt(float32(st.termLeft)+2.5*st.cellW, float32(st.termTop)+1.5*st.cellH)
	queue := func(ev pointer.Event) {
		r.Queue(ev)
		gioMouseFrame(st, r, now)
	}
	queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: pos})
	if st.selecting {
		t.Fatal("a mouse-captured left click started text selection instead of reporting")
	}
	wantPress := "\x1b[<0;3;2M"
	waitGioText(t, conn, wantPress)
	queue(pointer.Event{Kind: pointer.Release, Position: pos})
	waitGioText(t, conn, wantPress+"\x1b[<0;3;2m")
	if st.mouseReported != 0 {
		t.Fatalf("buttons still marked reported after release: %v", st.mouseReported)
	}

	// Shift is the long-standing escape hatch: it selects text even while
	// the program has captured the mouse, and no report is sent.
	sent := wantPress + "\x1b[<0;3;2m"
	r.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: pos, Modifiers: key.ModShift})
	gioMouseFrame(st, r, now)
	if !st.selecting {
		t.Fatal("Shift+click did not start text selection in a capturing TUI")
	}
	if got := conn.text(); got != sent {
		t.Fatalf("Shift+click wrote %q to the program, want unchanged %q", got, sent)
	}
	r.Queue(pointer.Event{Kind: pointer.Release, Position: pos, Modifiers: key.ModShift})
	gioMouseFrame(st, r, now)
	if st.selecting {
		t.Fatal("Shift selection did not end on release")
	}

	// Right and middle buttons also belong to the program once it captures.
	r.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary, Position: pos})
	gioMouseFrame(st, r, now)
	if st.menuOpen {
		t.Fatal("a captured right click opened Germ's menu")
	}
	waitGioText(t, conn, sent+"\x1b[<2;3;2M")
	r.Queue(pointer.Event{Kind: pointer.Release, Position: pos})
	gioMouseFrame(st, r, now)
	sent += "\x1b[<2;3;2M\x1b[<2;3;2m"
	waitGioText(t, conn, sent)

	st.a.mu.Lock()
	st.a.cfg.MiddleClick = "ignore" // otherwise middle paste wins over reporting
	st.a.mu.Unlock()
	r.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonTertiary, Position: pos})
	gioMouseFrame(st, r, now)
	sent += "\x1b[<1;3;2M"
	waitGioText(t, conn, sent)
	r.Queue(pointer.Event{Kind: pointer.Release, Position: pos})
	gioMouseFrame(st, r, now)
	sent += "\x1b[<1;3;2m"
	waitGioText(t, conn, sent)
}

// TestGioMouseDragAndWheelReachCapturingTUI covers the other two paths that
// go through the same terminal encoder: drag motion while a button is held,
// and wheel steps when the program requests mouse input.
func TestGioMouseDragAndWheelReachCapturingTUI(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	term := st.activeTerminal()
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h\x1b[?1002h"))
	now := time.Unix(21, 0)
	for range 3 {
		gioMouseFrame(st, r, now)
	}
	if st.cellW <= 0 || st.cellH <= 0 || st.snap.Cols < 6 || st.snap.Rows < 3 {
		t.Fatalf("test setup: grid %dx%d cells %vx%v", st.snap.Cols, st.snap.Rows, st.cellW, st.cellH)
	}
	pos := f32.Pt(float32(st.termLeft)+4.5*st.cellW, float32(st.termTop)+2.5*st.cellH)
	next := f32.Pt(float32(st.termLeft)+5.5*st.cellW, float32(st.termTop)+2.5*st.cellH)
	queue := func(ev pointer.Event) {
		r.Queue(ev)
		gioMouseFrame(st, r, now)
	}
	queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: pos})
	want := "\x1b[<0;5;3M"
	waitGioText(t, conn, want)
	queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: next})
	want += "\x1b[<32;6;3M"
	waitGioText(t, conn, want)
	queue(pointer.Event{Kind: pointer.Release, Position: next})
	want += "\x1b[<0;6;3m"
	waitGioText(t, conn, want)

	st.wheelAcc = 0
	queue(pointer.Event{Kind: pointer.Scroll, Position: next, Scroll: f32.Pt(0, 40)})
	want += "\x1b[<65;6;3M"
	waitGioText(t, conn, want)
	st.wheelAcc = 0
	queue(pointer.Event{Kind: pointer.Scroll, Position: next, Scroll: f32.Pt(0, -40)})
	want += "\x1b[<64;6;3M"
	waitGioText(t, conn, want)
}

// TestGioMouseWithoutCaptureStillScrollsSelectsAndOpensMenu guards the
// non-reporting path: fixing TUI capture must not take away text selection,
// the context menu, or ordinary scrollback with the wheel.
func TestGioMouseWithoutCaptureStillScrollsSelectsAndOpensMenu(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	term := st.activeTerminal()
	for i := range 36 {
		term.Feed([]byte(fmt.Sprintf("line %02d\r\n", i)))
	}
	now := time.Unix(23, 0)
	for range 3 {
		gioMouseFrame(st, r, now)
	}
	if st.cellW <= 0 || st.snap.Cols < 2 {
		t.Fatalf("test setup: no grid (%dx%d)", st.snap.Cols, st.snap.Rows)
	}
	pos := f32.Pt(float32(st.termLeft)+1.5*st.cellW, float32(st.termTop)+1.5*st.cellH)
	queue := func(ev pointer.Event) {
		r.Queue(ev)
		gioMouseFrame(st, r, now)
	}
	queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: pos})
	if !st.selecting {
		t.Fatal("an uncaptured left press did not start text selection")
	}
	queue(pointer.Event{Kind: pointer.Release, Position: pos})
	if st.selecting {
		t.Fatal("uncaptured selection did not end on release")
	}
	if got := conn.text(); got != "" {
		t.Fatalf("uncaptured selection reported mouse bytes %q", got)
	}

	st.wheelAcc = 0
	before := term.ScrollInfo().Offset
	queue(pointer.Event{Kind: pointer.Scroll, Position: pos, Scroll: f32.Pt(0, -40)})
	if after := term.ScrollInfo().Offset; after == before {
		t.Fatalf("ordinary wheel-up did not move scrollback: offset still %d", after)
	}

	queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary, Position: pos})
	if !st.menuOpen {
		t.Fatal("an uncaptured right click did not open Germ's menu")
	}
}

// TestGioShiftDragSelectsInCapturingTUI is the regression for Shift-drag
// text selection. With no existing selection ExtendSelection returns false;
// the gesture still has to be seeded with a Press so the following Drag
// produces actual text instead of only setting st.selecting.
func TestGioShiftDragSelectsInCapturingTUI(t *testing.T) {
	st, r, _ := newGioTextHarness(t)
	term := st.activeTerminal()
	term.Feed([]byte("hello world\r\nsecond line"))
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h"))
	if !term.MouseCaptured() {
		t.Fatal("test setup: terminal did not enter mouse button mode")
	}
	now := time.Unix(24, 0)
	for range 3 {
		gioMouseFrame(st, r, now)
	}
	p1 := f32.Pt(float32(st.termLeft)+1.5*st.cellW, float32(st.termTop)+1.5*st.cellH)
	p2 := f32.Pt(float32(st.termLeft)+6.5*st.cellW, float32(st.termTop)+1.5*st.cellH)
	queue := func(ev pointer.Event) {
		r.Queue(ev)
		gioMouseFrame(st, r, now)
	}
	queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: p1, Modifiers: key.ModShift})
	queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: p2, Modifiers: key.ModShift})
	if got := term.SelectedText(); got != "econd" {
		t.Fatalf("Shift-drag selected %q, want %q", got, "econd")
	}
	queue(pointer.Event{Kind: pointer.Release, Position: p2, Modifiers: key.ModShift})
	if st.selecting {
		t.Fatal("Shift selection did not end on release")
	}
	if got := term.SelectedText(); got != "econd" {
		t.Fatalf("selected text after release = %q, want %q", got, "econd")
	}
}
