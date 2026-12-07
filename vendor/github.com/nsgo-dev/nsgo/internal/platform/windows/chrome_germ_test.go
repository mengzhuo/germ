//go:build windows

package windows

import (
	"syscall"
	"testing"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestGermHiddenChromeClientCoversOrdinaryWindow drives a real
// WM_NCCALCSIZE through an HWND that is never shown. Calling the default
// procedure with a zero HWND would not reproduce the discarded borders.
func TestGermHiddenChromeClientCoversOrdinaryWindow(t *testing.T) {
	instance, _, _ := getModuleHandleW.Call(0)
	name := wide("NsgoGermHiddenChromeTest")
	w := &window{scale: 1}
	w.chrome.titleBar = driver.TitleBarHidden
	wc := wndClassEx{
		Size: uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc: syscall.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
			if message == wmNCCalcSize && w.hwnd == hwnd {
				if r, handled := w.ncCalcSize(wParam, lParam); handled {
					return r
				}
			}
			r, _, _ := defWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
			return r
		}),
		Instance:  instance,
		ClassName: name,
	}
	if atom, _, err := registerClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		t.Skipf("register the invisible test window class: %v", err)
	}
	hwnd, _, err := createWindowExW.Call(wsExToolWindow, uintptr(unsafe.Pointer(name)), 0,
		wsOverlappedWindow, 0, 0, 640, 480, 0, 0, instance, 0)
	if hwnd == 0 {
		t.Skipf("create the invisible test window: %v", err)
	}
	w.hwnd = hwnd
	t.Cleanup(func() { destroyWindow.Call(hwnd) })
	setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpFrameChanged|swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate)

	var outer, client rect
	getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&outer)))
	getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	wantWidth := outer.Right - outer.Left
	wantHeight := outer.Bottom - outer.Top - w.topBorder()
	if client.Right != wantWidth || client.Bottom != wantHeight {
		t.Fatalf("client size = %d×%d, want %d×%d without side or bottom non-client borders; outer = %+v, client = %+v",
			client.Right, client.Bottom, wantWidth, wantHeight, outer, client)
	}

	var origin point
	clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
	for _, tc := range []struct {
		name string
		at   point
		want uintptr
	}{
		{name: "left", at: point{X: origin.X, Y: origin.Y + client.Bottom/2}, want: htLeft},
		{name: "right", at: point{X: origin.X + client.Right - 1, Y: origin.Y + client.Bottom/2}, want: htRight},
		{name: "bottom", at: point{X: origin.X + client.Right/2, Y: origin.Y + client.Bottom - 1}, want: htBottom},
		{name: "bottom right", at: point{X: origin.X + client.Right - 1, Y: origin.Y + client.Bottom - 1}, want: htBottomRight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packed := uintptr(uint16(tc.at.X)) | uintptr(uint16(tc.at.Y))<<16
			if got := w.ncHitTest(packed); got != tc.want {
				t.Errorf("resize hit = %d, want %d at %+v", got, tc.want, tc.at)
			}
		})
	}
}
