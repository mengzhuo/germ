package config

import (
	"math"
	"path/filepath"
	"testing"
)

// TestWheelSettingsNormalize checks the defaults, the bounds and the
// direction choices a hand-edited file can carry.
func TestWheelSettingsNormalize(t *testing.T) {
	def := Default()
	if def.WheelSpeed != WheelSpeedDefault || def.WheelDirection != WheelDirectionNormal {
		t.Fatalf("wheel defaults are %v %q", def.WheelSpeed, def.WheelDirection)
	}
	cases := []struct {
		name      string
		speed     float64
		direction string
		wantSpeed float64
		wantDir   string
	}{
		{"zero", 0, "", WheelSpeedDefault, WheelDirectionNormal},
		{"negative", -2, "sideways", WheelSpeedDefault, WheelDirectionNormal},
		{"nan", math.NaN(), "INVERTED", WheelSpeedDefault, WheelDirectionNormal},
		{"inf", math.Inf(1), "inverted", WheelSpeedDefault, WheelDirectionInverted},
		{"below minimum", 0.05, "inverted", WheelSpeedMin, WheelDirectionInverted},
		{"above maximum", 99, "normal", WheelSpeedMax, WheelDirectionNormal},
		{"kept", 2.5, "inverted", 2.5, WheelDirectionInverted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			cfg.WheelSpeed = tc.speed
			cfg.WheelDirection = tc.direction
			cfg.Normalize()
			if cfg.WheelSpeed != tc.wantSpeed || cfg.WheelDirection != tc.wantDir {
				t.Errorf("wheel became %v %q, want %v %q", cfg.WheelSpeed, cfg.WheelDirection, tc.wantSpeed, tc.wantDir)
			}
		})
	}
}

// TestWheelSettingsRoundTrip checks that a chosen wheel speed and direction
// survive a save and load.
func TestWheelSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.WheelSpeed = 2.5
	cfg.WheelDirection = WheelDirectionInverted
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if got.WheelSpeed != 2.5 || got.WheelDirection != WheelDirectionInverted {
		t.Errorf("loaded wheel %v %q", got.WheelSpeed, got.WheelDirection)
	}
}
