//go:build windows

package app

import (
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Font files are read-only and stay mapped for the lifetime of the process.
// Parsing a CJK font allocates tens of megabytes of tables either way, but
// avoiding the os.ReadFile copy cuts the transient peak (and therefore the
// Go heap high-water mark) by the size of the font files.
var gioFontViews sync.Map // map[string][]byte
var gioFontViewsMu sync.Mutex

// gioReadFontFile returns a read-only memory mapping of path. The mapping is
// shared by every shaper that loads the same file; it is deliberately never
// unmapped, because a parsed font keeps slices into the mapped bytes.
func gioReadFontFile(path string) ([]byte, error) {
	if v, ok := gioFontViews.Load(path); ok {
		return v.([]byte), nil
	}
	gioFontViewsMu.Lock()
	defer gioFontViewsMu.Unlock()
	if v, ok := gioFontViews.Load(path); ok {
		return v.([]byte), nil
	}
	view, err := gioMapReadOnly(path)
	if err != nil {
		return os.ReadFile(path) // keep the old path if mapping is unavailable
	}
	gioFontViews.Store(path, view)
	return view, nil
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
	// Closing the mapping and file handles is valid: the view remains alive
	// until UnmapViewOfFile or process exit, and this cache never unmaps it.
	// unsafe.Add avoids an invalid uintptr-to-pointer conversion that go vet
	// would flag; addr is a live read-only MapViewOfFile address.
	base := unsafe.Add(unsafe.Pointer(nil), addr)
	return unsafe.Slice((*byte)(base), int(size)), nil
}
