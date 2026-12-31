//go:build !windows

package app

import "os"

func gioAcquireFontLease(path string) (*gioFontLease, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &gioFontLease{data: data}, nil
}
