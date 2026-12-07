//go:build windows

package locale

import "syscall"

// System returns the language Germ should start in: "zh" when Windows' own
// language for this user is Chinese, else "en".
func System() string {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")
	langID, _, _ := proc.Call()
	// The low 10 bits are the primary language; 0x04 is Chinese.
	switch uint16(langID) & 0x3ff {
	case 0x04:
		return "zh"
	}
	return "en"
}
