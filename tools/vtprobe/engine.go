package vtprobe

import (
	"errors"
	"fmt"
	"io"
	"sync"
)

type Transport interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
}

type Engine interface {
	Feed(p []byte) error
	Send(p []byte) error
	Paste(text string)
	Resize(cols, rows int) error
	Size() (cols, rows int)
	Text() string
	Close() error
}

func newEngine(name string, transport Transport) (Engine, error) {
	switch name {
	case "ghostty":
		return newGhostEngine(transport)
	case "x/vt":
		return newXVTEngine(transport)
	default:
		return nil, fmt.Errorf("unknown engine %q", name)
	}
}

type memoryTransport struct {
	reader    *io.PipeReader
	show      *io.PipeWriter
	capture   *Capture
	closeOnce sync.Once
}

func newMemoryTransport() *memoryTransport {
	r, w := io.Pipe()
	return &memoryTransport{reader: r, show: w, capture: newCapture(1 << 20)}
}

func (m *memoryTransport) Read(p []byte) (int, error) { return m.reader.Read(p) }

func (m *memoryTransport) Write(p []byte) (int, error) { return m.capture.Write(p) }

func (m *memoryTransport) Resize(cols, rows int) error {
	if cols < 1 || rows < 1 {
		return errors.New("invalid memory transport size")
	}
	return nil
}

func (m *memoryTransport) Close() error {
	m.closeOnce.Do(func() {
		_ = m.show.Close()
		_ = m.reader.Close()
		_ = m.capture.Close()
	})
	return nil
}
