//go:build windows

// Command winshot finds a window by process or title, brings it to the
// front, and saves what it shows as a PNG.
//
// It exists so a script can check what the desktop shows without
// PowerShell's Add-Type, which a restricted token can refuse. Everything is
// syscall: user32 and gdi32 through syscall.NewLazyDLL, no cgo.
//
//	go run ./tools/winshot -pid 1234 -out shot.png
//	go run ./tools/winshot -title Germ -width 1280 -height 820 -out shot.png
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procSetProcessDpiAwareness   = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDC                    = user32.NewProc("GetDC")
	dwmapi                       = syscall.NewLazyDLL("dwmapi.dll")
	procDwmGetWindowAttribute    = dwmapi.NewProc("DwmGetWindowAttribute")
	procReleaseDC                = user32.NewProc("ReleaseDC")

	gdiCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	gdiCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	gdiSelectObject           = gdi32.NewProc("SelectObject")
	gdiBitBlt                 = gdi32.NewProc("BitBlt")
	gdiGetDIBits              = gdi32.NewProc("GetDIBits")
	gdiDeleteObject           = gdi32.NewProc("DeleteObject")
	gdiDeleteDC               = gdi32.NewProc("DeleteDC")
)

type rect struct{ Left, Top, Right, Bottom int32 }

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [3]uint32
}

func main() {
	pid := flag.Int("pid", 0, "process whose window to capture")
	title := flag.String("title", "", "substring of the window's title")
	out := flag.String("out", "shot.png", "PNG file to write")
	width := flag.Int("width", 1280, "width to give the window")
	height := flag.Int("height", 820, "height to give the window")
	x := flag.Int("x", 40, "x to move the window to")
	y := flag.Int("y", 40, "y to move the window to")
	crop := flag.String("crop", "", "x,y,w,h region of the window to keep")
	scale := flag.Int("scale", 1, "integer zoom for the saved image")
	settle := flag.Duration("settle", 1400*time.Millisecond, "time to let it draw after moving")
	flag.Parse()

	// Physical pixels, whatever the display's scaling: -4 is
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2.
	procSetProcessDpiAwareness.Call(^uintptr(3))

	hwnd, name := find(uint32(*pid), *title)
	if hwnd == 0 {
		fmt.Fprintf(os.Stderr, "winshot: no window (pid %d, title %q)\n", *pid, *title)
		os.Exit(1)
	}
	procShowWindow.Call(hwnd, 9) // SW_RESTORE
	if *width > 0 && *height > 0 {
		// SWP_SHOWWINDOW keeps it visible while it moves and resizes.
		procSetWindowPos.Call(hwnd, 0, uintptr(*x), uintptr(*y), uintptr(*width), uintptr(*height), 0x0040)
	}
	procSetForegroundWindow.Call(hwnd)
	time.Sleep(*settle)

	// The window's visible frame, which is smaller than GetWindowRect's:
	// a Windows window's rect includes invisible resize borders, and
	// copying those shows what is behind them.
	var r rect
	const dwmwaExtendedFrameBounds = 9
	if ok, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds,
		uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); ok != 0 {
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	}
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w <= 0 || h <= 0 {
		fmt.Fprintf(os.Stderr, "winshot: window %q has no size\n", name)
		os.Exit(1)
	}

	img, err := capture(hwnd, r, w, h)
	if err == nil {
		img, err = fit(img, *crop, *scale)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "winshot: %v\n", err)
		os.Exit(1)
	}
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintf(os.Stderr, "winshot: %v\n", err)
		os.Exit(1)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		fmt.Fprintf(os.Stderr, "winshot: %v\n", err)
		os.Exit(1)
	}
	if err := f.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "winshot: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("winshot: %q %dx%d at %d,%d -> %s\n", name, w, h, r.Left, r.Top, *out)
}

// fit crops and zooms an image as -crop and -scale ask.
func fit(src image.Image, crop string, scale int) (image.Image, error) {
	if crop != "" {
		var x, y, w, h int
		if _, err := fmt.Sscanf(crop, "%d,%d,%d,%d", &x, &y, &w, &h); err != nil {
			return nil, fmt.Errorf("crop must be x,y,w,h: %w", err)
		}
		b := src.Bounds()
		rect := image.Rect(x, y, min(x+w, b.Dx()), min(y+h, b.Dy())).Add(b.Min)
		cropped := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		for yy := rect.Min.Y; yy < rect.Max.Y; yy++ {
			for xx := rect.Min.X; xx < rect.Max.X; xx++ {
				cropped.Set(xx-rect.Min.X, yy-rect.Min.Y, src.At(xx, yy))
			}
		}
		src = cropped
	}
	if scale <= 1 {
		return src, nil
	}
	b := src.Bounds()
	zoomed := image.NewNRGBA(image.Rect(0, 0, b.Dx()*scale, b.Dy()*scale))
	for yy := 0; yy < b.Dy()*scale; yy++ {
		for xx := 0; xx < b.Dx()*scale; xx++ {
			zoomed.Set(xx, yy, src.At(b.Min.X+xx/scale, b.Min.Y+yy/scale))
		}
	}
	return zoomed, nil
}

// find returns a visible window of pid, or else one whose title holds want.
func find(pid uint32, want string) (uintptr, string) {
	var pidWindow uintptr
	var pidName string
	var titleWindow uintptr
	var titleName string

	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
			return 1
		}
		var proc uint32
		procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&proc)))
		name := windowText(hwnd)
		if pid != 0 && proc == pid && pidWindow == 0 && name != "" {
			pidWindow, pidName = hwnd, name
		}
		if want != "" && titleWindow == 0 && strings.Contains(name, want) {
			titleWindow, titleName = hwnd, name
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)

	if pidWindow != 0 {
		return pidWindow, pidName
	}
	return titleWindow, titleName
}

// windowText returns a window's title.
func windowText(hwnd uintptr) string {
	var buf [512]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// capture copies the screen inside r, falling back to PrintWindow when the
// current desktop does not allow BitBlt from the screen device context.
func capture(hwnd uintptr, r rect, w, h int) (image.Image, error) {
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, screen)

	mem, _, _ := gdiCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer gdiDeleteDC.Call(mem)

	bitmap, _, _ := gdiCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	if bitmap == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer gdiDeleteObject.Call(bitmap)
	gdiSelectObject.Call(mem, bitmap)

	const srcCopy = 0x00CC0020
	if ok, _, bitErr := gdiBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.Left), uintptr(r.Top), srcCopy); ok == 0 {
		// PW_RENDERFULLCONTENT also asks WebView and DirectComposition content
		// to draw, rather than returning only the window frame.
		const pwRenderFullContent = 0x00000002
		if printed, _, printErr := user32.NewProc("PrintWindow").Call(hwnd, mem, pwRenderFullContent); printed == 0 {
			return nil, fmt.Errorf("BitBlt failed: %v; PrintWindow failed: %v", bitErr, printErr)
		}
	}

	// A top-down 32-bit DIB: a negative height puts the first row on top.
	buf := make([]byte, w*h*4)
	info := bitmapInfo{Header: bitmapInfoHeader{
		Size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:    int32(w),
		Height:   -int32(h),
		Planes:   1,
		BitCount: 32,
	}}
	if n, _, err := gdiGetDIBits.Call(mem, bitmap, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&info)), 0); n == 0 {
		return nil, fmt.Errorf("GetDIBits failed: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.SetNRGBA(i%w, i/w, color.NRGBA{R: buf[i*4+2], G: buf[i*4+1], B: buf[i*4], A: 255})
	}
	return img, nil
}
