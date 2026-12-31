package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Old configs may still carry the removed frame-rate settings. They must load
// normally: json.Unmarshal ignores unknown fields and Normalize uses defaults.
func TestLegacyFrameRateFieldsAreIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{"lang":"en","frameRate":120,"redrawRate":5}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile with removed fields: %v", err)
	}
	if cfg.Lang != "en" {
		t.Fatalf("lang = %q, want en", cfg.Lang)
	}
}
