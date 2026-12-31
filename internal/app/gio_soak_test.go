//go:build uipreview

package app

import (
	"image"
	"testing"
	"time"

	gio "gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"
)

func BenchmarkGioSoak(b *testing.B) {
	st, r, hw := previewState(b, 1180, 760, false)
	now := time.Unix(1000, 0)
	frame := func() {
		fe := gio.FrameEvent{
			Now:    now,
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Size:   image.Pt(1180, 760),
			Source: r.Source(),
			Frame: func(ops *op.Ops) {
				r.Frame(ops)
				if err := hw.Frame(ops); err != nil {
					b.Fatal(err)
				}
			},
		}
		st.frame(fe)
		now = now.Add(16 * time.Millisecond)
	}
	for range 10 {
		frame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		frame()
	}
}
