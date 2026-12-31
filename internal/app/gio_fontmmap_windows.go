//go:build windows

package app

import (
	"errors"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Font files are read-only and mapped instead of copied, because a CJK font
// parse already allocates tens of megabytes of tables and the extra file
// copy raises the Go heap high-water mark. The mappings live in a bounded
// ring: a shaper leases the views it uses, and only an unreferenced slot may
// be unmapped for a new font.
const gioFontViewSlots = 8

type gioFontView struct {
	path string
	data []byte
	refs int
}

type gioFontViewCache struct {
	mu    sync.Mutex
	slots []*gioFontView
	next  int
}

var gioFontViews gioFontViewCache

// gioAcquireFontLease returns a read-only mapping of path and pins it until
// Release. A cache miss reuses an unreferenced ring slot. If every slot is in
// use by a live shaper, it falls back to a garbage-collectable heap copy.
func gioAcquireFontLease(path string) (*gioFontLease, error) {
	return gioFontViews.acquire(path)
}

func (c *gioFontViewCache) acquire(path string) (*gioFontLease, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.slots == nil {
		c.slots = make([]*gioFontView, gioFontViewSlots)
	}
	for _, view := range c.slots {
		if view != nil && view.path == path {
			view.refs++
			return c.lease(view), nil
		}
	}
	slot := -1
	for i := range c.slots {
		idx := (c.next + i) % len(c.slots)
		if c.slots[idx] == nil || c.slots[idx].refs == 0 {
			slot = idx
			break
		}
	}
	if slot < 0 {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return &gioFontLease{data: data}, nil
	}
	if old := c.slots[slot]; old != nil {
		if err := gioUnmapView(old.data); err != nil {
			return nil, err
		}
		c.slots[slot] = nil
	}
	data, err := gioMapReadOnly(path)
	if err != nil {
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return &gioFontLease{data: data}, nil
	}
	view := &gioFontView{path: path, data: data, refs: 1}
	c.slots[slot] = view
	c.next = (slot + 1) % len(c.slots)
	return c.lease(view), nil
}

func (c *gioFontViewCache) lease(view *gioFontView) *gioFontLease {
	return &gioFontLease{
		data: view.data,
		release: func() {
			c.mu.Lock()
			if view.refs > 0 {
				view.refs--
			}
			c.mu.Unlock()
		},
	}
}

func gioUnmapView(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	return windows.UnmapViewOfFile(uintptr(unsafe.Pointer(&data[0])))
}

func gioMapReadOnly(path string) ([]byte, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	size := st.Size()
	if size <= 0 || uint64(size) > uint64(^uintptr(0)) {
		return nil, os.ErrInvalid
	}
	mapHandle, err := windows.CreateFileMapping(h, nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(mapHandle)
	addr, err := windows.MapViewOfFile(mapHandle, windows.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		return nil, err
	}
	if addr == 0 {
		return nil, errors.New("font mapping returned a null address")
	}
	// Closing the mapping and file handles is valid: the view remains alive
	// until UnmapViewOfFile. unsafe.Add avoids an invalid uintptr-to-pointer
	// conversion that go vet would flag; addr is a live read-only view.
	base := unsafe.Add(unsafe.Pointer(nil), addr)
	return unsafe.Slice((*byte)(base), int(size)), nil
}
