//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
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

// fontFileForFamily finds the regular-weight font file Windows associates
// with an installed family. Gio resolves a requested typeface by family name
// only from fonts loaded into its shaper, so the picker needs this file in
// order to make the chosen family available.
func fontFileForFamily(family string) string {
	family = strings.ToLower(strings.TrimSpace(family))
	if family == "" {
		return ""
	}
	const keyPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`
	bestScore, best := 1000, ""
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := k.ReadValueNames(-1)
		for _, name := range names {
			base, _, _ := strings.CutLast(name, " (")
			for part := range strings.SplitSeq(base, "&") {
				p := strings.ToLower(strings.TrimSpace(part))
				score := -1
				if p == family {
					score = 0
				} else if rest, ok := strings.CutPrefix(p, family+" "); ok {
					switch {
					case rest == "regular" || rest == "normal" || rest == "book" || rest == "roman":
						score = 1
					case strings.Contains(rest, "italic") || strings.Contains(rest, "oblique"):
						score = 3
					default:
						score = 2
					}
				}
				if score < 0 || score >= bestScore {
					continue
				}
				v, _, err := k.GetStringValue(name)
				if err != nil {
					continue
				}
				if file := fontRegistryPath(v); file != "" {
					bestScore, best = score, file
				}
			}
		}
		k.Close()
		if bestScore == 0 {
			break
		}
	}
	return best
}

// fontRegistryPath resolves a Fonts registry value to a real file. Per-user
// fonts use absolute paths; machine fonts are relative to %WINDIR%\Fonts.
func fontRegistryPath(v string) string {
	v = strings.Trim(strings.TrimSpace(v), `"`)
	if v == "" {
		return ""
	}
	if filepath.IsAbs(v) {
		return v
	}
	if root := os.Getenv("WINDIR"); root != "" {
		p := filepath.Join(root, "Fonts", v)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		p := filepath.Join(local, "Microsoft", "Windows", "Fonts", filepath.Base(v))
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
