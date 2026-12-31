package app

import (
	"io"
	"sync"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/text"
	"gioui.org/widget/material"
	"github.com/mengzhuo/germ/internal/terminal"
)

type gioRecordConn struct {
	*io.PipeReader
	w   *io.PipeWriter
	mu  sync.Mutex
	buf []byte
}

func (c *gioRecordConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.buf = append(c.buf, p...)
	c.mu.Unlock()
	return len(p), nil
}
func (c *gioRecordConn) Close() error { _ = c.w.Close(); return c.PipeReader.Close() }

func TestGioCtrlBWritesSTX(t *testing.T) {
	r, w := io.Pipe()
	conn := &gioRecordConn{PipeReader: r, w: w}
	term, err := terminal.New(terminal.Options{Conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	term.Resize(20, 5)
	a := New(Options{Open: func(terminal.Options) (Session, error) { return term, nil }})
	if err := a.open(); err != nil {
		t.Fatal(err)
	}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	st := &gioState{a: a, th: th}
	st.filters = gioKeyFilters(&st.keyTag)
	router := new(input.Router)
	gioInputFrame(t, st, router)
	gioInputFrame(t, st, router)
	router.Queue(key.Event{Name: "B", Modifiers: key.ModCtrl, State: key.Press})
	gioInputFrame(t, st, router)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		conn.mu.Lock()
		n := len(conn.buf)
		conn.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	conn.mu.Lock()
	got := append([]byte(nil), conn.buf...)
	conn.mu.Unlock()
	if string(got) != "\x02" {
		t.Fatalf("Ctrl+B wrote %q, want STX", got)
	}
}
