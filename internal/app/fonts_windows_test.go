//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlatformFontsReturnsCleanUniqueFamilies(t *testing.T) {
	fonts := platformFonts()
	if len(fonts) == 0 {
		t.Log("GDI returned no families; the settings control will use its input fallback")
		return
	}
	seen := map[string]bool{}
	for _, f := range fonts {
		if strings.TrimSpace(f.name) == "" || strings.HasPrefix(f.name, "@") {
			t.Errorf("invalid family %#v", f)
		}
		key := strings.ToLower(f.name)
		if seen[key] {
			t.Errorf("duplicate family %q", f.name)
		}
		seen[key] = true
	}
}

func TestFontFileForFamilyFindsConsolas(t *testing.T) {
	path := fontFileForFamily("Consolas")
	if path == "" {
		t.Skip("Consolas is not installed")
	}
	if base := strings.ToLower(filepath.Base(path)); base != "consola.ttf" {
		t.Fatalf("Consolas resolved to %q, want consola.ttf", base)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("resolved font file %q: %v", path, err)
	}
}
