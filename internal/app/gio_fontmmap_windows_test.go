//go:build windows

package app

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGioReadFontFileMapsSharedView(t *testing.T) {
	root := os.Getenv("WINDIR")
	if root == "" {
		root = os.Getenv("SystemRoot")
	}
	path := filepath.Join(root, "Fonts", "seguisym.ttf")
	if _, err := os.Stat(path); err != nil {
		t.Skip(err)
	}
	a, err := gioReadFontFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := gioReadFontFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) == 0 || &a[0] != &b[0] {
		t.Fatalf("second read returned a different view (%p vs %p)", &a[0], &b[0])
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, disk) {
		t.Fatal("mapped bytes differ from the font file")
	}
	// The view is cached for the process lifetime, not a heap copy.
	runtime.GC()
	if a[len(a)-1] != disk[len(disk)-1] {
		t.Fatal("mapped view was invalidated")
	}
}
