package vtprobe

import (
	"errors"
	"io"
	"sync"
	"time"

	vt "github.com/charmbracelet/x/vt"
)

type xvtEngine struct {
	mu        sync.Mutex
	emu       *vt.SafeEmulator
	transport Transport
	readDone  chan struct{}
	replyDone chan struct{}
	closeOnce sync.Once
	closeErr  error
}

func newXVTEngine(transport Transport) (Engine, error) {
	x := &xvtEngine{
		emu:       vt.NewSafeEmulator(80, 24),
		transport: transport,
		readDone:  make(chan struct{}),
		replyDone: make(chan struct{}),
	}
	go x.readProgram()
	go x.readReplies()
	return x, nil
}

func (x *xvtEngine) readProgram() {
	defer close(x.readDone)
	buf := make([]byte, 64<<10)
	for {
		n, err := x.transport.Read(buf)
		if n > 0 && x.Feed(buf[:n]) != nil {
			return
		}
		if err != nil {
			return
		}
	}
}

func (x *xvtEngine) readReplies() {
	defer close(x.replyDone)
	buf := make([]byte, 4096)
	for {
		n, err := x.emu.Read(buf)
		if n > 0 {
			if _, writeErr := x.transport.Write(buf[:n]); writeErr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (x *xvtEngine) Feed(p []byte) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	_, err := x.emu.Write(p)
	return err
}

func (x *xvtEngine) Send(p []byte) error {
	x.emu.SendText(string(p))
	return nil
}

func (x *xvtEngine) Paste(text string) { x.emu.Paste(text) }

func (x *xvtEngine) Resize(cols, rows int) error {
	if cols < 1 || rows < 1 {
		return errors.New("invalid x/vt size")
	}
	x.mu.Lock()
	x.emu.Resize(cols, rows)
	x.mu.Unlock()
	return x.transport.Resize(cols, rows)
}

func (x *xvtEngine) Size() (int, int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	bounds := x.emu.Bounds()
	return bounds.Dx(), bounds.Dy()
}

func (x *xvtEngine) Text() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.emu.String()
}

func (x *xvtEngine) Close() error {
	x.closeOnce.Do(func() {
		_ = x.emu.Close()
		_ = x.transport.Close()
		for _, done := range []chan struct{}{x.readDone, x.replyDone} {
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				x.closeErr = errors.Join(x.closeErr, io.ErrNoProgress)
			}
		}
	})
	return x.closeErr
}
