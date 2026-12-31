package app

import (
	"os"
	"sync"
)

// gioFontLease keeps one memory-mapped font view alive until Release. The
// parsed faces carry slices into its bytes, so mapping code must not unmap a
// view while any lease (and therefore any shaper using it) is alive.
type gioFontLease struct {
	data    []byte
	release func()
	once    sync.Once
}

// Release drops this lease. It is safe to call more than once or on nil.
func (l *gioFontLease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		if l.release != nil {
			l.release()
		}
	})
}

// gioFontLoader collects the leases acquired while building one font
// collection; the caller transfers them to the shaper it creates.
type gioFontLoader struct {
	leases []*gioFontLease
}

func (l *gioFontLoader) read(path string) ([]byte, error) {
	if l == nil {
		return os.ReadFile(path)
	}
	lease, err := gioAcquireFontLease(path)
	if err != nil {
		return nil, err
	}
	l.leases = append(l.leases, lease)
	return lease.data, nil
}

func (l *gioFontLoader) releaseLast() {
	if n := len(l.leases); n > 0 {
		l.leases[n-1].Release()
		l.leases = l.leases[:n-1]
	}
}
