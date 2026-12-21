//go:build !windows

package app

import "os"

func gioReadFontFile(path string) ([]byte, error) { return os.ReadFile(path) }
