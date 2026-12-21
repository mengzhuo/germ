//go:build !windows

package app

// Germ's installed-font selector currently has a Windows backend only.
func platformFonts() []fontFamily { return nil }

// fontFileForFamily needs the Windows font registry backend.
func fontFileForFamily(string) string { return "" }
