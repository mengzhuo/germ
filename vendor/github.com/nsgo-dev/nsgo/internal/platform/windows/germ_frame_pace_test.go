//go:build windows

package windows

import (
	"testing"
	"time"
)

// A 2 Hz cursor blink must not run the 60 Hz frame clock: frameDue is the
// pacing decision, tested without a window.
func TestFrameDue(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		last time.Time
		rate float64
		want bool
	}{
		{"no rate runs every frame", now, 0, true},
		{"first tick runs", time.Time{}, 2, true},
		{"2 Hz, 100ms later", now.Add(-100 * time.Millisecond), 2, false},
		{"2 Hz, 600ms later", now.Add(-600 * time.Millisecond), 2, true},
		{"60 Hz, 10ms later", now.Add(-10 * time.Millisecond), 60, false},
		{"60 Hz, 20ms later", now.Add(-20 * time.Millisecond), 60, true},
	}
	for _, c := range cases {
		if got := frameDue(c.last, now, c.rate); got != c.want {
			t.Errorf("%s: frameDue = %v, want %v", c.name, got, c.want)
		}
	}
}
