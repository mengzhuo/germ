package app

import (
	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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

// TestGioTabStripAddFollowsTabs verifies the new-tab button sits immediately
// after the tab run (with the 2dp gap), not beside the settings/window
// controls at the far right, and that a pointer click there still opens a tab.
func TestGioTabStripAddFollowsTabs(t *testing.T) {
	st, r := newGioInputHarness(t)
	gioTabFrame(t, st, r)
	views, _ := st.a.snapshot()
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(1200, 760)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	total := 0
	for i := range views {
		total += gioTabNaturalWidth(gtx, st.th, views[i].label(i))
		if i > 0 {
			total += 2
		}
	}
	if want := 8 + total + 2; st.addButton.Min.X != want {
		t.Fatalf("new-tab button starts at x=%d, want right after tabs at x=%d (button=%v)", st.addButton.Min.X, want, st.addButton)
	}
	if st.addButton.Empty() || st.addButton.Min.Y < 0 || st.addButton.Max.Y > gioTabBarHeight {
		t.Fatalf("new-tab button has invalid bounds %v", st.addButton)
	}
	before := len(st.a.tabs)
	pos := f32.Pt(float32(st.addButton.Min.X+st.addButton.Dx()/2), float32(st.addButton.Min.Y+st.addButton.Dy()/2))
	r.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: pos})
	gioTabFrame(t, st, r)
	r.Queue(pointer.Event{Kind: pointer.Release, Position: pos})
	gioTabFrame(t, st, r)
	if len(st.a.tabs) != before+1 {
		t.Fatalf("click on followed new-tab button opened %d tabs, want %d", len(st.a.tabs), before+1)
	}
}
