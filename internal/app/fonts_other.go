//go:build !windows

package app

// Germ's installed-font selector currently has a Windows backend only.
func platformFonts() []fontFamily { return nil }
