//go:build !windows

package app

// gioSystemLight has no settings source outside Windows; dark is the default.
func gioSystemLight() bool { return false }
