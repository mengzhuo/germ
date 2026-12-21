package app

import (
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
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

func gioTabFrame(t *testing.T, st *gioState, r *input.Router) int {
	t.Helper()
	gtx := layout.Context{
		Ops:         &st.ops,
		Source:      r.Source(),
		Constraints: layout.Exact(image.Pt(1200, 760)),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	event.Op(gtx.Ops, &st.keyTag)
	h := st.tabStrip(gtx)
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	r.Frame(gtx.Ops)
	gtx.Ops.Reset()
	return h
}

func TestGioTabStripClicks(t *testing.T) {
	st, r := newGioInputHarness(t)
	st.a.Open()
	if len(st.a.tabs) != 2 || st.a.active != 1 {
		t.Fatalf("setup: tabs=%d active=%d", len(st.a.tabs), st.a.active)
	}
	for i := 0; i < 2; i++ {
		gioTabFrame(t, st, r)
	}
	st.tabClicks[0].Click()
	gioTabFrame(t, st, r)
	if st.a.active != 0 {
		t.Fatalf("tab face click did not activate tab 0: active=%d", st.a.active)
	}
	st.closeClicks[0].Click()
	gioTabFrame(t, st, r)
	if len(st.a.tabs) != 1 {
		t.Fatalf("close click did not close tab: tabs=%d", len(st.a.tabs))
	}
	st.addClick.Click()
	gioTabFrame(t, st, r)
	if len(st.a.tabs) != 2 {
		t.Fatalf("plus click did not open a tab: tabs=%d", len(st.a.tabs))
	}
}
