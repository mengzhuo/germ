//go:build windows

package app

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	fontUser32       = windows.NewLazySystemDLL("user32.dll")
	fontGDI32        = windows.NewLazySystemDLL("gdi32.dll")
	fontGetDC        = fontUser32.NewProc("GetDC")
	fontReleaseDC    = fontUser32.NewProc("ReleaseDC")
	fontEnumFamilies = fontGDI32.NewProc("EnumFontFamiliesExW")
)

// logFontW is the prefix and face name of Windows LOGFONTW used by
// EnumFontFamiliesExW. Its fixed layout is part of the Win32 ABI.
type logFontW struct {
	height         int32
	width          int32
	escapement     int32
	orientation    int32
	weight         int32
	italic         byte
	underline      byte
	strikeOut      byte
	charSet        byte
	outPrecision   byte
	clipPrecision  byte
	quality        byte
	pitchAndFamily byte
	faceName       [32]uint16
}

// platformFonts reads installed families without creating a window. Failure
// returns no families, for which the settings panel keeps its text input.
func platformFonts() []fontFamily {
	dc, _, _ := fontGetDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer fontReleaseDC.Call(0, dc)

	var found []fontFamily
	callback := syscall.NewCallback(func(entry *logFontW, _, _, _ uintptr) uintptr {
		name := windows.UTF16ToString(entry.faceName[:])
		if name != "" {
			found = append(found, fontFamily{
				name:      name,
				monospace: entry.pitchAndFamily&0x03 == 0x01, // FIXED_PITCH
			})
		}
		return 1
	})
	var query logFontW // zero charSet is DEFAULT_CHARSET
	fontEnumFamilies.Call(dc, uintptr(unsafe.Pointer(&query)), callback, 0, 0)
	return normalizeFonts(found, "")
}
