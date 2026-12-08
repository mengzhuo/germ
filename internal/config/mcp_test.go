package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMCPSettings keeps external control on by default, keeps it on for a
// settings file written before it existed, and remembers an explicit off.
func TestMCPSettings(t *testing.T) {
	cfg := Default()
	if !cfg.MCPEnabled {
		t.Fatal("external control is off by default")
	}
	if cfg.MCPAddress != MCPAddressDefault {
		t.Errorf("mcp address = %q, want %q", cfg.MCPAddress, MCPAddressDefault)
	}
	token, err := NewMCPToken()
	if err != nil || len(token) != 32 {
		t.Fatalf("NewMCPToken = %q, %v; want 32 hex characters", token, err)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	// A settings file written before external control existed has no field.
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.MCPEnabled {
		t.Fatal("a file without mcpEnabled turned external control off")
	}

	loaded.Font.LetterSpacing = 25
	loaded.Font.LineSpacing = -1
	loaded.Normalize()
	if loaded.Font.LetterSpacing != 20 || loaded.Font.LineSpacing != 0 {
		t.Errorf("spacing = %v/%v, want 20/0", loaded.Font.LetterSpacing, loaded.Font.LineSpacing)
	}

	loaded.Glow = 150
	loaded.Normalize()
	if loaded.Glow != 100 {
		t.Errorf("glow = %d, want it clamped to 100", loaded.Glow)
	}
	loaded.Glow = -5
	loaded.Normalize()
	if loaded.Glow != 0 {
		t.Errorf("glow = %d, want it clamped to 0", loaded.Glow)
	}

	loaded.CursorImage = "  C:/cursor.png  "
	loaded.Normalize()
	if loaded.CursorImage != "C:/cursor.png" {
		t.Errorf("cursor image = %q, want it trimmed", loaded.CursorImage)
	}

	loaded.MCPEnabled = false
	loaded.MCPAddress = "127.0.0.1:24531"
	if err := Save(path, loaded); err != nil {
		t.Fatal(err)
	}
	again, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if again.MCPEnabled {
		t.Fatal("an explicit off did not persist")
	}
	if again.MCPAddress != "127.0.0.1:24531" {
		t.Errorf("mcp address = %q", again.MCPAddress)
	}
}
