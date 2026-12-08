package config

import "testing"

// TestFrameRateNormalize keeps the frame rate inside the range the window can
// use, and fills a missing one with the default.
func TestFrameRateNormalize(t *testing.T) {
	cfg := Default()
	if cfg.FrameRate != FrameRateDefault {
		t.Fatalf("default frame rate = %d, want %d", cfg.FrameRate, FrameRateDefault)
	}
	for _, c := range []struct{ in, want int }{
		{0, FrameRateDefault},
		{5, FrameRateMin},
		{1000, FrameRateMax},
		{120, 120},
	} {
		cfg := Default()
		cfg.FrameRate = c.in
		cfg.Normalize()
		if cfg.FrameRate != c.want {
			t.Errorf("frame rate %d became %d, want %d", c.in, cfg.FrameRate, c.want)
		}
	}
}
