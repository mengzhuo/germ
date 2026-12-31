//go:build uipreview

package app

import (
	"image"
	"testing"
	"time"
)

func gioTestCursorPixels(t *testing.T, st *gioState, hw interface{ Screenshot(*image.RGBA) error }, x, y int) int {
	t.Helper()
	img := image.NewRGBA(image.Rectangle{Max: image.Pt(1180, 760)})
	if err := hw.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	c := gioScreenColor(st.snap.CursorColor)
	x0 := st.termLeft + int(float32(x)*st.cellW)
	y0 := st.termTop + int(float32(y)*st.cellH)
	n := 0
	for py := y0; py < y0+int(st.cellH); py++ {
		for px := x0; px < x0+int(st.cellW); px++ {
			i := img.PixOffset(px, py)
			if img.Pix[i+3] > 250 && img.Pix[i] == c.R && img.Pix[i+1] == c.G && img.Pix[i+2] == c.B {
				n++
			}
		}
	}
	return n
}

func TestGioCursorOnlyAtCurrentCell(t *testing.T) {
	st, r, hw := previewState(t, 1180, 760, false)
	st.a.cfg.CursorBlink = false
	term := st.activeTerminal()
	term.Feed([]byte("\x1b[5;100H"))
	previewFrames(t, st, r, hw, 1180, 760, 2, time.Unix(1000, 0))
	if !st.snap.CursorVisible || st.snap.CursorX != 99 || st.snap.CursorY != 4 {
		t.Fatalf("cursor = (%d,%d) visible=%v", st.snap.CursorX, st.snap.CursorY, st.snap.CursorVisible)
	}
	if got := gioTestCursorPixels(t, st, hw, 99, 4); got == 0 {
		t.Fatal("new cursor cell has no cursor-colored pixels")
	}
	term.Feed([]byte("\x1b[6;100H"))
	previewFrames(t, st, r, hw, 1180, 760, 1, time.Unix(1001, 0))
	if st.snap.CursorX != 99 || st.snap.CursorY != 5 {
		t.Fatalf("moved cursor = (%d,%d)", st.snap.CursorX, st.snap.CursorY)
	}
	if got := gioTestCursorPixels(t, st, hw, 99, 4); got != 0 {
		t.Fatalf("old cursor cell still has %d cursor-colored pixels", got)
	}
	if got := gioTestCursorPixels(t, st, hw, 99, 5); got == 0 {
		t.Fatal("new cursor cell has no cursor-colored pixels")
	}
}
