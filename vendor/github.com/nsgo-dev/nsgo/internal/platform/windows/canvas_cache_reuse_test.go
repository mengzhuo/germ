package windows

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// A redraw keeps the previous ops buffer for the next animated damage
// comparison instead of dropping its capacity with the drawing.
func TestSetDrawingKeepsLastOpsBuffer(t *testing.T) {
	c := &canvasCache{last: make([]driver.DrawOp, 4), spare: make([]driver.DrawOp, 2)}
	d := driver.NewDrawing(nil)
	c.setDrawing(d)
	if cap(c.last) < 4 {
		t.Fatalf("last ops capacity = %d after a new drawing, want >= 4", cap(c.last))
	}
	if len(c.last) != 0 {
		t.Fatalf("last ops length = %d after a new drawing, want 0", len(c.last))
	}
}
