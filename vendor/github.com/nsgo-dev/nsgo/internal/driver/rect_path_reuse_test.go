package driver

import "testing"

func TestFillRectReusesItsPathOps(t *testing.T) {
	d := NewDrawing(nil)
	d.FillRect(1, 2, 3, 4)
	first := &d.rectPath.ops[0]
	d.StrokeRect(5, 6, 7, 8)
	second := &d.rectPath.ops[0]
	if first != second {
		t.Fatal("FillRect and StrokeRect allocated a new path")
	}
	if d.rectPath.ops[0].X != 5 || d.rectPath.ops[0].Y != 6 {
		t.Fatalf("reused rect path kept old coordinates: %+v", d.rectPath.ops[0])
	}
}
