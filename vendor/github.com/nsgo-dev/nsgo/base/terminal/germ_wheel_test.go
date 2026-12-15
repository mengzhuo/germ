package terminal

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// A wheel speed multiplies the alternate screen's arrow keys and a reversed
// direction turns them around.
func TestGermWheelSpeedAndDirection(t *testing.T) {
	cases := []struct {
		name   string
		speed  float64
		invert bool
		want   string
	}{
		{"default", 0, false, strings.Repeat("\x1b[A", 3)},
		{"double", 2, false, strings.Repeat("\x1b[A", 6)},
		{"inverted", 0, true, strings.Repeat("\x1b[B", 3)},
		{"double inverted", 2, true, strings.Repeat("\x1b[B", 6)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, term, conn, ref := behaviorMouseApp(t, func(v *View) {
				v.WheelSpeed = tc.speed
				v.WheelInvert = tc.invert
			})
			behaviorMouseMode(app, term, "\x1b[?1049h\x1b[?1007h", true)
			app.Post(func() {
				ref.v.wheel(core.WheelEvent{Delta: core.Point{Y: 33}})
			})
			app.Settle()
			behaviorMouseInput(t, app, term, conn, tc.want)
		})
	}
}
