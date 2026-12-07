//go:build windows

package app

import (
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
