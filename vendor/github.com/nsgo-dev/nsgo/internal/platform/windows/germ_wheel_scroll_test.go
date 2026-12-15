package windows

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// A scroll view's wheel speed scales its offset step and its direction can
// reverse it without changing the rest of the candidate.
func TestGermWheelScrollConfig(t *testing.T) {
	base := scrollCandidate{
		scroll:  driver.ScrollConfig{},
		frame:   driver.Size{Width: 100, Height: 100},
		content: driver.Size{Width: 100, Height: 1000},
		offset:  driver.Point{Y: 300},
	}
	cases := []struct {
		name   string
		speed  float64
		invert bool
		want   driver.Point
	}{
		{"default", 0, false, driver.Point{Y: 201}},
		{"double", 2, false, driver.Point{Y: 102}},
		{"inverted", 0, true, driver.Point{Y: 399}},
		{"double inverted", 2, true, driver.Point{Y: 498}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			c.scroll.WheelSpeed = tc.speed
			c.scroll.WheelInvert = tc.invert
			got, ok := scrollCandidateOffset(c, driver.Point{Y: -99}, false)
			if !ok || got != tc.want {
				t.Errorf("offset = %v, %v; want %v, true", got, ok, tc.want)
			}
		})
	}
}
