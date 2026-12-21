package app

import (
	"image"
	"io"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/mengzhuo/germ/internal/terminal"
)

type gioTestConn struct {
	*io.PipeReader
	w *io.PipeWriter
}

func (c *gioTestConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *gioTestConn) Close() error                { c.w.Close(); return c.PipeReader.Close() }

func TestGioTerminalSnapshotDraws(t *testing.T) {
	r, w := io.Pipe()
	term, err := terminal.New(terminal.Options{Conn: &gioTestConn{r, w}})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { term.Close() })
	term.Resize(20, 5)
	term.Feed([]byte("hello\r\nworld"))
	a := &App{}
	a.tabs = []*tab{{term: term}}
	a.active = 0
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	st := &gioState{a: a, th: th}
	gtx := layout.Context{Ops: &st.ops, Constraints: layout.Exact(image.Pt(400, 200)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	st.drawTerminal(gtx, 0)
	if st.snap.Cols == 0 || st.snap.Rows == 0 {
		t.Fatal("no snapshot")
	}
	st.drawTerminal(gtx, 0)
	if st.snap.Cols < 20 || st.snap.Rows < 5 {
		t.Fatalf("snapshot size %dx%d, want at least 20x5", st.snap.Cols, st.snap.Rows)
	}
	found := false
	for _, c := range st.snap.Cells {
		if c.Text == "h" {
			found = true
			break
		}
	}
	if !found {
		t.Logf("cols=%d rows=%d", st.snap.Cols, st.snap.Rows)
		n := 0
		for i, c := range st.snap.Cells {
			if c.Text != " " {
				t.Logf("cell %d=%q fg=%v", i, c.Text, c.FG)
				n++
				if n > 30 {
					break
				}
			}
		}
		t.Logf("non-space count=%d", n)
		t.Fatal("hello text not in snapshot")
	}
	if st.cellW <= 1 {
		t.Fatal("cell width not measured")
	}
}
