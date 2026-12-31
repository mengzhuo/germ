package terminal

import (
	"io"
	"sync"
	"testing"
	"time"
)

// ctrlBConn records the bytes a session writes to its program.
type ctrlBConn struct {
	*io.PipeReader
	w   *io.PipeWriter
	mu  sync.Mutex
	buf []byte
}

func (c *ctrlBConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.buf = append(c.buf, p...)
	c.mu.Unlock()
	return len(p), nil
}
func (c *ctrlBConn) Close() error { _ = c.w.Close(); return c.PipeReader.Close() }

func TestEncodeKeyCtrlB(t *testing.T) {
	if got := EncodeKey("ctrl+b", KeyModes{}); string(got) != "\x02" {
		t.Fatalf("EncodeKey(ctrl+b) = %q, want STX", got)
	}
}

func TestSendKeyCtrlB(t *testing.T) {
	r, w := io.Pipe()
	conn := &ctrlBConn{PipeReader: r, w: w}
	term, err := New(Options{Conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(20, 5)
	if !term.SendKey("ctrl+b") {
		t.Fatal("SendKey(ctrl+b) returned false")
	}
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
		t.Fatalf("SendKey(ctrl+b) wrote %q, want STX", got)
	}
}
