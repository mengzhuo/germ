package app

import (
	"image"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func newGioInputHarness(t *testing.T) (*gioState, *input.Router) {
	t.Helper()
	c := newCounting(t)
	c.Open()
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	st := &gioState{a: c.App, th: th}
	st.filters = gioKeyFilters(&st.keyTag)
	t.Cleanup(st.releaseGioFontLeases)
	return st, new(input.Router)
}

func gioInputFrame(t *testing.T, st *gioState, r *input.Router) {
	t.Helper()
	gtx := layout.Context{
		Ops:         &st.ops,
		Source:      r.Source(),
		Constraints: layout.Exact(image.Pt(800, 600)),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Now:         time.Unix(1, 0),
	}
	event.Op(gtx.Ops, &st.keyTag)
	st.handleKeys(gtx)
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	r.Frame(gtx.Ops)
	gtx.Ops.Reset()
}

func TestGioKeyboardFocusShortcuts(t *testing.T) {
	st, r := newGioInputHarness(t)
	if len(st.a.tabs) != 1 {
		t.Fatalf("initial tabs = %d", len(st.a.tabs))
	}
	gioInputFrame(t, st, r) // establish focus
	gioInputFrame(t, st, r)
	gioInputFrame(t, st, r)
	r.Queue(key.Event{Name: "T", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	gioInputFrame(t, st, r)
	if len(st.a.tabs) != 2 {
		t.Fatalf("Ctrl+Shift+T did not open a tab: %d tabs", len(st.a.tabs))
	}
	beforeCycle := st.a.active
	r.Queue(key.Event{Name: key.NameTab, Modifiers: key.ModCtrl, State: key.Press})
	gioInputFrame(t, st, r)
	if st.a.active == beforeCycle {
		t.Fatalf("Ctrl+Tab did not cycle: active=%d", st.a.active)
	}
	r.Queue(key.Event{Name: "1", Modifiers: key.ModCtrl, State: key.Press})
	gioInputFrame(t, st, r)
	if st.a.active != 0 {
		t.Fatalf("Ctrl+1 did not activate first tab: active=%d", st.a.active)
	}
	r.Queue(key.Event{Name: "W", Modifiers: key.ModCtrl | key.ModShift, State: key.Press})
	gioInputFrame(t, st, r)
	if len(st.a.tabs) != 1 {
		t.Fatalf("Ctrl+Shift+W did not close a tab: %d tabs", len(st.a.tabs))
	}
	r.Queue(key.Event{Name: ",", Modifiers: key.ModCtrl, State: key.Press})
	gioInputFrame(t, st, r)
	if st.settings == nil {
		t.Fatal("Ctrl+, did not open settings")
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	gioInputFrame(t, st, r)
	if st.settings != nil {
		t.Fatal("Escape did not close settings")
	}
}
