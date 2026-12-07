package app

import (
	"github.com/nsgo-dev/nsgo/core"
)

// radialMotion applies a fixed-center visible arc immediately on resize.
// Zero offsets are retained as the redraw signal and hit-testing contract.
type radialMotion struct {
	value   *core.Signal[[]radialPoint]
	layout  radialLayout
	target  *radialLayout
	window  core.Size
	current []radialPoint
	stopped bool
}

func newRadialMotion(cx *core.Scope, value *core.Signal[[]radialPoint], layout radialLayout) *radialMotion {
	m := &radialMotion{value: value, layout: layout}
	cx.Cleanup(m.Stop)
	return m
}

func (m *radialMotion) Resize(size core.Size) {
	if m.stopped || m.window == size {
		return
	}
	m.window = size
	m.layout = newRadialLayoutInWindowWithMetrics(
		radialToCore(m.layout.Center), len(m.layout.Sectors),
		m.layout.MinimumDiameter, m.layout.TextSize, m.layout.Padding, size,
	)
	if m.target != nil {
		*m.target = m.layout
	}
	m.current = make([]radialPoint, len(m.layout.Sectors))
	m.value.Set(append([]radialPoint(nil), m.current...))
}

func (m *radialMotion) Stop() {
	m.stopped = true
}

func (m *radialMotion) Offsets() []radialPoint {
	return append([]radialPoint(nil), m.current...)
}
