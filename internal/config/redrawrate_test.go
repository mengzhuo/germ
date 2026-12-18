package config

import "testing"

// TestRedrawRateNormalize keeps the terminal redraw cap in its allowed
// range and lets a missing value use the default.
func TestRedrawRateNormalize(t *testing.T) {
	cfg := Default()
	if cfg.RedrawRate != RedrawRateDefault {
		t.Fatalf("default redraw rate = %d, want %d", cfg.RedrawRate, RedrawRateDefault)
	}
	for _, c := range []struct{ in, want int }{
		{0, RedrawRateDefault},
		{1, RedrawRateMin},
		{2, 2},
		{1000, RedrawRateMax},
		{24, 24},
	} {
		cfg := Default()
		cfg.RedrawRate = c.in
		cfg.Normalize()
		if cfg.RedrawRate != c.want {
			t.Errorf("redraw rate %d became %d, want %d", c.in, cfg.RedrawRate, c.want)
		}
	}
}
