package vtprobe

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	errCaptureTimeout  = errors.New("reply capture timeout")
	errCaptureOverflow = errors.New("reply capture overflow")
	errCaptureClosed   = errors.New("reply capture closed")
)

type Capture struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int
	overflow bool
	closed   bool
	changed  chan struct{}
}

func newCapture(limit int) *Capture {
	return &Capture{limit: limit, changed: make(chan struct{}, 1)}
}

func (c *Capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	remaining := c.limit - c.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = c.buf.Write(p[:remaining])
			c.overflow = true
		} else {
			_, _ = c.buf.Write(p)
		}
	} else if len(p) > 0 {
		c.overflow = true
	}
	c.mu.Unlock()
	c.signal()
	return len(p), nil
}

func (c *Capture) Take(marker []byte, timeout time.Duration) ([]byte, error) {
	if len(marker) == 0 {
		return nil, errors.New("empty capture marker")
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		c.mu.Lock()
		if c.overflow {
			c.mu.Unlock()
			return nil, errCaptureOverflow
		}
		if i := bytes.Index(c.buf.Bytes(), marker); i >= 0 {
			got := append([]byte(nil), c.buf.Bytes()[:i]...)
			c.buf.Next(i + len(marker))
			c.mu.Unlock()
			return got, nil
		}
		closed := c.closed
		c.mu.Unlock()
		if closed {
			return nil, errCaptureClosed
		}
		select {
		case <-c.changed:
		case <-deadline.C:
			return nil, fmt.Errorf("%w waiting for %x", errCaptureTimeout, marker)
		}
	}
}

func (c *Capture) TakeN(n int, timeout time.Duration) ([]byte, error) {
	if n < 0 {
		return nil, errors.New("invalid capture record length")
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		c.mu.Lock()
		if c.overflow {
			c.mu.Unlock()
			return nil, errCaptureOverflow
		}
		if c.buf.Len() >= n {
			got := append([]byte(nil), c.buf.Next(n)...)
			c.mu.Unlock()
			return got, nil
		}
		closed := c.closed
		c.mu.Unlock()
		if closed {
			return nil, errCaptureClosed
		}
		select {
		case <-c.changed:
		case <-deadline.C:
			return nil, fmt.Errorf("%w waiting for %d bytes", errCaptureTimeout, n)
		}
	}
}

func (c *Capture) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.signal()
	return nil
}

func (c *Capture) signal() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}
