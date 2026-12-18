package driver

import "testing"

// A new canvas recording replaces the bound arguments but keeps the ops
// buffer CanvasOps filled for the previous recording.
func TestBindCanvasKeepsCanvasOpsBuffer(t *testing.T) {
	a := NewAnimator(func(Event) {})
	d := NewDrawing(nil)
	for i := 0; i < 64; i++ {
		d.FillRect(float32(i), 0, 1, 1)
	}
	a.BindCanvas(7, []DrawSlot{{Op: 0, Arg: ArgX}})
	first := a.CanvasOps(7, d)
	if len(first) == 0 {
		t.Fatal("CanvasOps returned no ops")
	}
	a.BindCanvas(7, []DrawSlot{{Op: 0, Arg: ArgY}})
	second := a.CanvasOps(7, d)
	if len(second) != len(first) {
		t.Fatalf("CanvasOps length changed from %d to %d", len(first), len(second))
	}
	if &first[0] != &second[0] {
		t.Fatal("BindCanvas discarded the CanvasOps buffer")
	}
}
