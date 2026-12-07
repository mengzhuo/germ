//go:build windows

// Command winclick right-clicks the terminal area of a visible window.
// It is a small screenshot helper and uses only the Windows API, without cgo.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                     = syscall.NewLazyDLL("user32.dll")
	procEnumWindows            = user32.NewProc("EnumWindows")
	procGetWindowTextW         = user32.NewProc("GetWindowTextW")
	procIsWindowVisible        = user32.NewProc("IsWindowVisible")
	procSetProcessDpiAwareness = user32.NewProc("SetProcessDpiAwarenessContext")
	procShowWindow             = user32.NewProc("ShowWindow")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procPostMessage            = user32.NewProc("PostMessageW")
)

type rect struct{ Left, Top, Right, Bottom int32 }

type point struct{ X, Y int32 }

func main() {
	title := flag.String("title", "Germ", "substring of the window title")
	flag.Parse()

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2.
	procSetProcessDpiAwareness.Call(^uintptr(3))
	hwnd := find(*title)
	if hwnd == 0 {
		fmt.Fprintf(os.Stderr, "winclick: no visible window titled %q\n", *title)
		os.Exit(1)
	}
	procShowWindow.Call(hwnd, 9) // SW_RESTORE
	procSetWindowPos.Call(hwnd, 0, 40, 40, 1280, 820, 0x0040)
	procSetForegroundWindow.Call(hwnd)
	time.Sleep(1200 * time.Millisecond)

	var r rect
	if ok, _, err := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		fmt.Fprintf(os.Stderr, "winclick: GetClientRect failed: %v\n", err)
		os.Exit(1)
	}
	p := point{X: (r.Right - r.Left) / 2, Y: (r.Bottom - r.Top) * 11 / 20}
	lparam := uintptr(uint32(uint16(p.X)) | uint32(uint16(p.Y))<<16)
	const (
		wmRbuttondown = 0x0204
		wmRbuttonup   = 0x0205
		mkRbutton     = 0x0002
	)
	if ok, _, err := procPostMessage.Call(hwnd, wmRbuttondown, mkRbutton, lparam); ok == 0 {
		fmt.Fprintf(os.Stderr, "winclick: posting right-button down failed: %v\n", err)
		os.Exit(1)
	}
	time.Sleep(60 * time.Millisecond)
	if ok, _, err := procPostMessage.Call(hwnd, wmRbuttonup, 0, lparam); ok == 0 {
		fmt.Fprintf(os.Stderr, "winclick: posting right-button up failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("winclick: right-clicked %q at client %d,%d\n", *title, p.X, p.Y)
}

func find(want string) uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		if found != 0 {
			return 0
		}
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
			return 1
		}
		var buf [512]uint16
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if strings.Contains(syscall.UTF16ToString(buf[:n]), want) {
			found = hwnd
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}
