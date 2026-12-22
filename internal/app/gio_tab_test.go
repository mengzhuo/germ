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
	"image/color"
	"testing"
	"time"

	"github.com/mengzhuo/germ/internal/shell"
	"github.com/mengzhuo/germ/internal/terminal"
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

// TestGioActiveTabTracksTerminalBackground checks that the active chip follows
// the page color the terminal really paints, including a program's OSC 11
// override, instead of the UI theme's raised color.
func TestGioActiveTabTracksTerminalBackground(t *testing.T) {
	st, r, _ := newGioTextHarness(t)
	if got, want := st.gioActiveTabBackground(st.gioColorsFor()), gioThemeColor(st.a.gioTerminalTheme(st.gioLight()).Background); got != want {
		t.Fatalf("first-frame tab background = %v, want theme fallback %v", got, want)
	}
	for range 4 {
		gioMouseFrame(st, r, time.Unix(40, 0))
	}
	if st.snap.Cols < 1 || st.snap.Rows < 1 {
		t.Fatalf("no terminal snapshot: %dx%d", st.snap.Cols, st.snap.Rows)
	}
	colors := st.gioColorsFor()
	if got, want := st.gioActiveTabBackground(colors), gioScreenColor(st.snap.Background); got != want {
		t.Fatalf("active tab background = %v, want terminal page background %v", got, want)
	}
	before := st.gioActiveTabBackground(colors)
	st.activeTerminal().Feed([]byte("\x1b]11;#123456\x07"))
	for range 2 {
		gioMouseFrame(st, r, time.Unix(41, 0))
	}
	if got := st.snap.Background; got != (terminal.ScreenColor{R: 0x12, G: 0x34, B: 0x56}) {
		t.Fatalf("snapshot background = %+v, want OSC 11 color", got)
	}
	after := st.gioActiveTabBackground(st.gioColorsFor())
	if after.R != 0x12 || after.G != 0x34 || after.B != 0x56 {
		t.Fatalf("active tab did not resample the page: got %v, before %v", after, before)
	}
}

// TestGioActiveTabInkContrastsWithPage checks the adaptively chosen active
// label/control/accent colors against light, dark and mid-gray page samples.
func TestGioActiveTabInkContrastsWithPage(t *testing.T) {
	bgs := []color.NRGBA{
		{R: 0, G: 0, B: 0, A: 0xff},
		{R: 0x1e, G: 0x1e, B: 0x1e, A: 0xff},
		{R: 0x12, G: 0x34, B: 0x56, A: 0xff},
		{R: 0x80, G: 0x80, B: 0x80, A: 0xff},
		{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	}
	for _, ui := range []gioColors{gioDefaultTheme(false), gioDefaultTheme(true)} {
		for _, bg := range bgs {
			c := gioActiveTabColors(ui, bg)
			wantText := 7.0
			white, black := color.NRGBA{A: 0xff, R: 0xff, G: 0xff, B: 0xff}, color.NRGBA{A: 0xff}
			if max := max(gioContrast(white, bg), gioContrast(black, bg)); wantText > max {
				wantText = max
			}
			if got := gioContrast(c.text, bg); got+1e-9 < wantText {
				t.Errorf("text on %v contrast = %.2f, want >= %.2f (best possible %.2f)", bg, got, wantText, max(gioContrast(white, bg), gioContrast(black, bg)))
			}
			if got := gioContrast(c.muted, bg); got < 4.5 {
				t.Errorf("muted ink on %v contrast = %.2f, want >= 4.5", bg, got)
			}
			if got := gioContrast(c.accent, bg); got < 4.5 {
				t.Errorf("accent on %v contrast = %.2f, want >= 4.5", bg, got)
			}
		}
	}
}
