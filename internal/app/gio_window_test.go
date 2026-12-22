package app

import (
	"image"
	"testing"

	gio "gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/unit"
)

func TestGioWindowOptionsAreTitleless(t *testing.T) {
	var cfg gio.Config
	for _, opt := range gioWindowOptions() {
		opt(unit.Metric{PxPerDp: 1, PxPerSp: 1}, &cfg)
	}
	if cfg.Decorated {
		t.Fatal("native window decorations/title bar are back")
	}
	if cfg.Title != "Germ" {
		t.Fatalf("window title = %q, want Germ (taskbar title, not a titlebar)", cfg.Title)
	}
}

func gioChromeFrame(t *testing.T, st *gioState, r *input.Router) {
	t.Helper()
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(800, 600)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	st.tabStrip(gtx)
	r.Frame(gtx.Ops)
	gtx.Ops.Reset()
}

func TestGioTitlebarDragAreaAndWindowButtons(t *testing.T) {
	st, r := newGioInputHarness(t)
	if len(st.a.tabs) != 1 {
		t.Fatalf("test setup: tabs=%d, want 1", len(st.a.tabs))
	}
	gioChromeFrame(t, st, r)
	gioChromeFrame(t, st, r) // the second frame builds the hit tree from the first
	actionAt := func(x int) (system.Action, bool) {
		return r.ActionAt(f32.Pt(float32(x), 22))
	}
	for _, tc := range []struct {
		name string
		x    int
		want system.Action
	}{
		{"blank tab strip drags the window", 595, system.ActionMove},
		{"minimize", 700, system.ActionMinimize},
		{"maximize", 740, system.ActionMaximize},
		{"close", 780, system.ActionClose},
	} {
		if got, ok := actionAt(tc.x); !ok || got != tc.want {
			t.Errorf("%s at x=%d: action=%v ok=%v, want %v", tc.name, tc.x, got, ok, tc.want)
		}
	}
	plusCenter := st.addButton.Min.X + st.addButton.Dx()/2
	for _, x := range []int{60, plusCenter, 673} { // tab, new-tab, settings
		if got, ok := actionAt(x); ok {
			t.Errorf("clickable chrome at x=%d got window action %v; its click would be stolen", x, got)
		}
	}
	// Maximized windows expose restore, not another maximize.
	st.maximized = true
	gioChromeFrame(t, st, r)
	if got, ok := actionAt(740); !ok || got != system.ActionUnmaximize {
		t.Fatalf("maximized window button action=%v ok=%v, want ActionUnmaximize", got, ok)
	}
}
