package driver

import "testing"

func TestBindCanvasKeepsCanvasOpsBufferThroughSlotlessDrawing(t *testing.T) {
	a := NewAnimator(func(Event) {})
	d := NewDrawing(nil)
	for i := 0; i < 64; i++ {
		d.FillRect(float32(i), 0, 1, 1)
	}
	a.BindCanvas(9, []DrawSlot{{Op: 0, Arg: ArgX}})
	first := a.CanvasOps(9, d)
	a.BindCanvas(9, nil)
	if got := a.CanvasOps(9, d); &got[0] != &d.Ops[0] {
		t.Fatal("slotless CanvasOps did not return the drawing ops directly")
	}
	a.BindCanvas(9, []DrawSlot{{Op: 0, Arg: ArgY}})
	second := a.CanvasOps(9, d)
	if &first[0] != &second[0] {
		t.Fatal("a slotless drawing discarded the CanvasOps buffer")
	}
}
