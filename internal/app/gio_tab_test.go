package app

import (
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"image"
	"testing"

	"github.com/mengzhuo/germ/internal/shell"
)

func TestGioTabStripHasHeight(t *testing.T) {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	a := &App{opts: Options{Shell: shell.Shell{Name: "bash"}}, active: 0}
	a.tabs = []*tab{{title: "one"}, {title: "two"}}
	st := &gioState{a: a, th: th}
	var r input.Router
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(1200, 760)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	h := st.tabStrip(gtx)
	if h < 10 {
		t.Fatalf("tab strip height = %d", h)
	}
	t.Logf("tab strip height=%d, constraints=%v", h, gtx.Constraints)
}
