package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveOverwritesExistingAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	first := Default()
	if err := Save(path, first); err != nil {
		t.Fatal(err)
	}
	second := Default()
	second.Font.Size = 21
	if err := Save(path, second); err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Font.Size != 21 {
		t.Fatalf("overwritten size = %v, want 21", got.Font.Size)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temporary file was left behind")
	}
}
