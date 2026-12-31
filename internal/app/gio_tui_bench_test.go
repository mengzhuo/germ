//go:build uipreview

package app

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	gio "gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"
)

// benchTUIUpdate returns a full-screen, colour TUI frame with enough mixed
// ASCII/CJK text to exercise shaping, bitmap checks and glyph outline caching.
func benchTUIUpdate(frame int) string {
	var b strings.Builder
	for row := 0; row < 36; row++ {
		fmt.Fprintf(&b, "\x1b[%d;1H\x1b[38;5;%dm%04d %s %06d\x1b[0m",
			row+1, 16+(row+frame)%216, row,
			strings.Repeat("TUI scrollback line with CJK 中文 mixed content ", 2), frame*37+row)
	}
	return b.String()
}

// BenchmarkGioTUIUpdate measures the headless Gio path for a terminal whose
// visible content changes every frame. It complements BenchmarkGioSoak, which
// renders an unchanging screen and therefore mostly exercises the row cache.
func BenchmarkGioTUIUpdate(b *testing.B) {
	const w, h = 1180, 760
	st, r, hw := previewState(b, w, h, false)
	term := st.activeTerminal()
	if term == nil {
		b.Fatal("no active terminal")
	}
	now := time.Unix(1000, 0)
	frame := func(n int) {
		term.Feed([]byte(benchTUIUpdate(n)))
		fe := gio.FrameEvent{
			Now:    now,
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Size:   image.Pt(w, h),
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
	for i := 0; i < 5; i++ {
		frame(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; b.Loop(); n++ {
		frame(n + 5)
	}
}
