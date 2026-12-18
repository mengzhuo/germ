package app

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
)

func closeFloat(a, b float64) bool { return math.Abs(a-b) < 0.001 }

func TestRadialGeometryEqualSectorsAndClockwiseOrder(t *testing.T) {
	for _, count := range []int{1, 2, 4, 10} {
		layout := newRadialLayout(core.Point{X: 600, Y: 400}, count, 400)
		if len(layout.Sectors) != count || layout.Center != (radialPoint{X: 600, Y: 400}) {
			t.Fatalf("count %d: layout = %+v", count, layout)
		}
		if count == 1 {
			continue
		}
		first := layout.Sectors[0].Content
		if !closeFloat(first.X, 600) || first.Y >= 400 {
			t.Errorf("first content = %+v, want straight up", first)
		}
		span := layout.Sectors[0].End - layout.Sectors[0].Start
		previous := -math.Pi / 2
		for i, sector := range layout.Sectors {
			if !closeFloat(sector.End-sector.Start, span) {
				t.Errorf("sector %d span = %v, want the common %v", i, sector.End-sector.Start, span)
			}
			angle := math.Atan2(sector.Content.Y-400, sector.Content.X-600)
			if angle < -math.Pi/2 {
				angle += 2 * math.Pi
			}
			if i > 0 && angle <= previous {
				t.Errorf("sector %d is not clockwise: %v after %v", i, angle, previous)
			}
			previous = angle
			if len(sector.Polygon) < 4 {
				t.Errorf("sector %d has only %d polygon points", i, len(sector.Polygon))
			}
		}
	}
}

func TestRadialGeometryFontSizeControlsMetrics(t *testing.T) {
	for _, tc := range []struct {
		name         string
		fontSize     float64
		diameter     float64
		wantText     float64
		wantIcon     float64
		wantMinimum  float64
		wantDiameter float64
	}{
		{name: "below minimum", fontSize: 4, diameter: 280, wantText: 4, wantIcon: 8, wantMinimum: 280, wantDiameter: 280},
		{name: "default and 230", fontSize: 13, diameter: 230, wantText: 13, wantIcon: 24, wantMinimum: 230, wantDiameter: 230},
		{name: "default and 280", fontSize: 13, diameter: 280, wantText: 13, wantIcon: 24, wantMinimum: 280, wantDiameter: 280},
		{name: "default and 437", fontSize: 13, diameter: 437, wantText: 13, wantIcon: 24, wantMinimum: 437, wantDiameter: 437},
		{name: "default and 560", fontSize: 13, diameter: 560, wantText: 13, wantIcon: 24, wantMinimum: 560, wantDiameter: 560},
		{name: "sixteen", fontSize: 16, diameter: 280, wantText: 16, wantIcon: 29, wantMinimum: 280, wantDiameter: 280},
		{name: "maximum", fontSize: 24, diameter: 280, wantText: 24, wantIcon: 40, wantMinimum: 280, wantDiameter: 280},
		{name: "above maximum", fontSize: 72, diameter: 560, wantText: 72, wantIcon: 40, wantMinimum: 560, wantDiameter: 560},
		{name: "fractional user minimum", fontSize: 10, diameter: 437, wantText: 10, wantIcon: 18, wantMinimum: 437, wantDiameter: 437},
		{name: "zero", fontSize: 0, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
		{name: "negative", fontSize: -8, diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
		{name: "NaN", fontSize: math.NaN(), diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
		{name: "infinite", fontSize: math.Inf(1), diameter: 400, wantText: 13, wantIcon: 24, wantMinimum: 400, wantDiameter: 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := newRadialLayoutWithFontSize(core.Point{X: 400, Y: 300}, 10, tc.diameter, tc.fontSize)
			if !closeFloat(layout.TextSize, tc.wantText) || !closeFloat(layout.IconSize, tc.wantIcon) {
				t.Fatalf("text/icon = %v/%v, want %v/%v", layout.TextSize, layout.IconSize, tc.wantText, tc.wantIcon)
			}
			if !closeFloat(layout.MinimumDiameter, tc.wantMinimum) || !closeFloat(layout.Diameter, tc.wantDiameter) {
				t.Fatalf("minimum/diameter = %v/%v, want %v/%v", layout.MinimumDiameter, layout.Diameter, tc.wantMinimum, tc.wantDiameter)
			}
			wantCloseRadius := math.Max(tc.wantText, 0.85*tc.wantIcon/2)
			if !closeFloat(layout.CloseRadius, wantCloseRadius) ||
				!closeFloat(layout.InnerRadius, wantCloseRadius+config.RadialPaddingDefault) ||
				!closeFloat(layout.CloseIconSize, 0.85*tc.wantIcon) ||
				!closeFloat(layout.IconTop, 0.90*tc.wantIcon) ||
				!closeFloat(layout.TextBaseline, 0.75*tc.wantIcon) {
				t.Fatalf("derived geometry does not match the icon metrics: %+v", layout)
			}
		})
	}
}

func TestRadialGeometryCompactDiskUsesFontDrivenMinima(t *testing.T) {
	layout := newRadialLayoutWithMetrics(core.Point{X: 600, Y: 400}, 10, 1, 4, 0)
	if !closeFloat(layout.CloseRadius, 4) || !closeFloat(layout.MinimumDiameter, 8) {
		t.Fatalf("font-driven minima = close %v, diameter %v; want 4/8", layout.CloseRadius, layout.MinimumDiameter)
	}
	wantOuter := 18.2 // close 4 + iconTop 7.2 + baseline 6 + text descent 1
	if !closeFloat(layout.OuterRadius, wantOuter) || !closeFloat(layout.Diameter, 36.4) {
		t.Fatalf("compact outer/diameter = %v/%v, want %v/36.4", layout.OuterRadius, layout.Diameter, wantOuter)
	}
	if layout.CloseRadius < layout.CloseIconSize/2 {
		t.Fatal("the compact center clips its close icon")
	}
}

func TestRadialGeometryTextWidthUsesIconMetrics(t *testing.T) {
	for _, fontSize := range []float64{10, 13, 24} {
		layout := newRadialLayoutWithFontSize(core.Point{X: 600, Y: 400}, 10, 280, fontSize)
		contentRadius := (layout.InnerRadius + layout.OuterRadius) / 2
		textRadius := contentRadius + 0.60*layout.IconSize
		for i, sector := range layout.Sectors {
			wantWidth := math.Max(0, 2*textRadius*math.Sin((sector.End-sector.Start)/2)-2*layout.Padding)
			if !closeFloat(sector.TextWidth, wantWidth) {
				t.Errorf("font %v sector %d text width = %v, want %v", fontSize, i, sector.TextWidth, wantWidth)
			}
			measure := func(text string) float64 { return float64(utf8.RuneCountInString(text)) * layout.TextSize }
			const label = "Reset text size"
			fitted := fitRadialText(label, sector.TextWidth, measure)
			if fitted != "" && fitted != label {
				t.Errorf("font %v sector %d fitted %q is neither complete nor hidden", fontSize, i, fitted)
			}
			if fitted == label && measure(fitted) > sector.TextWidth+0.001 {
				t.Errorf("font %v sector %d label exceeds its width", fontSize, i)
			}
		}
	}
}

func TestRadialGeometryConfigurablePadding(t *testing.T) {
	for _, tc := range []struct {
		name    string
		padding float64
		want    float64
	}{
		{name: "zero", padding: 0, want: 0},
		{name: "default", padding: 8, want: 8},
		{name: "fractional", padding: 12.5, want: 12.5},
		{name: "maximum", padding: 64, want: 64},
		{name: "negative", padding: -5, want: 0},
		{name: "above maximum", padding: 100, want: 64},
		{name: "NaN", padding: math.NaN(), want: 8},
		{name: "infinite", padding: math.Inf(1), want: 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := newRadialLayoutWithMetrics(core.Point{X: 600, Y: 400}, 10, 400, 13, tc.padding)
			if !closeFloat(layout.Padding, tc.want) || !closeFloat(layout.InnerRadius, layout.CloseRadius+tc.want) {
				t.Fatalf("padding/inner = %v/%v, want %v/%v", layout.Padding, layout.InnerRadius, tc.want, layout.CloseRadius+tc.want)
			}
			contentHeight := layout.IconTop + layout.TextBaseline + layout.TextSize/4
			wantOuter := math.Max(200, layout.InnerRadius+2*tc.want+contentHeight)
			if !closeFloat(layout.OuterRadius, wantOuter) || !closeFloat(layout.Diameter, 2*wantOuter) {
				t.Fatalf("outer/diameter = %v/%v, want %v/%v", layout.OuterRadius, layout.Diameter, wantOuter, 2*wantOuter)
			}
			for i, sector := range layout.Sectors {
				contentRadius := (layout.InnerRadius + layout.OuterRadius) / 2
				textRadius := contentRadius + 0.60*layout.IconSize
				wantWidth := math.Max(0, 2*textRadius*math.Sin((sector.End-sector.Start)/2)-2*tc.want)
				if !closeFloat(sector.TextWidth, wantWidth) {
					t.Errorf("sector %d width = %v, want %v", i, sector.TextWidth, wantWidth)
				}
			}
		})
	}
}

func radialDrawnIconSizes(t *testing.T, app *nsgotest.App) (float64, float64) {
	t.Helper()
	var scales []float32
	for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
		if op.Kind == core.DrawScale && op.X == op.Y {
			scales = append(scales, op.X)
		}
	}
	if len(scales) < 2 {
		t.Fatalf("recorded only %d icon scales", len(scales))
	}
	return float64(scales[0]) * 24, float64(scales[len(scales)-1]) * 24
}

func TestRadialIconsFollowDefaultFontMetrics(t *testing.T) {
	for _, diameter := range []float64{280, 560} {
		t.Run(fmt.Sprintf("diameter-%v", diameter), func(t *testing.T) {
			cfg := config.Default()
			cfg.MenuStyle, cfg.RadialSize = config.MenuStyleRadial, diameter
			cfg.MenuItems = []string{"new-tab"}
			a := New(Options{Config: cfg, Open: func(o terminal.Options) (Session, error) {
				return &fakeSession{lastOpt: o}, nil
			}})
			t.Cleanup(a.Close)
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				a.cx = cx
				a.rev = core.NewSignal(cx, 0)
				a.menuOpen = core.NewSignal(cx, true)
				return a.radialOverlay(cx, &tab{}, core.Point{X: 600, Y: 400})
			}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
			app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
			var iconAt, textAt radialPoint
			var foundIcon, foundText bool
			for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
				switch {
				case op.Kind == core.DrawTranslate && !foundIcon:
					iconAt, foundIcon = radialPoint{X: float64(op.X), Y: float64(op.Y)}, true
				case op.Kind == core.DrawFillText && !foundText:
					textAt, foundText = radialPoint{X: float64(op.X), Y: float64(op.Y)}, true
				}
			}
			actionIcon, closeIcon := radialDrawnIconSizes(t, app)
			if !closeFloat(actionIcon, 24) || !closeFloat(closeIcon, 20.4) {
				t.Errorf("action/close icons = %v/%v, want 24/20.4", actionIcon, closeIcon)
			}
			layout := newRadialLayout(core.Point{X: 600, Y: 400}, 1, diameter)
			content := layout.Sectors[0].Content
			wantIcon := radialPoint{X: content.X - layout.IconSize/2, Y: content.Y - layout.IconTop}
			if !foundIcon || !closeFloat(iconAt.X, wantIcon.X) || !closeFloat(iconAt.Y, wantIcon.Y) {
				t.Errorf("action icon origin = %+v (found %v), want %+v", iconAt, foundIcon, wantIcon)
			}
			if !foundText || !closeFloat(textAt.Y, content.Y+layout.TextBaseline) {
				t.Errorf("label baseline = %v (found %v), want %v", textAt.Y, foundText, content.Y+layout.TextBaseline)
			}
		})
	}
}

func TestRadialOverlayUsesCurrentTerminalFontSize(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	sh := uiShell(t)
	term, err := terminal.New(terminal.Options{Command: append([]string{sh.Path}, sh.Args...), Dir: "."})
	if err != nil {
		t.Fatalf("start the terminal: %v", err)
	}
	t.Cleanup(func() { term.Close() })
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleRadial
	cfg.MenuItems = []string{"new-tab"}
	a := New(Options{Config: cfg, Open: func(o terminal.Options) (Session, error) {
		return &fakeSession{lastOpt: o}, nil
	}})
	t.Cleanup(a.Close)
	tb := &tab{term: term, ref: &terminal.Ref{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.cx = cx
		a.rev = core.NewSignal(cx, 0)
		a.menuOpen = core.NewSignal(cx, false)
		return a.radialMenu(tb, terminal.View{
			Terminal: term, Ref: tb.ref, Font: core.Font{Size: core.Points(cfg.Font.Size)},
			AutoFocus: true, NoKeyBar: true, RightClickAction: terminal.RightClickIgnore,
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, TestID: "terminal",
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(2*time.Second, func() bool { return len(app.Query("id:terminal-screen")) == 1 })
	app.Focus("id:terminal")
	app.Key("ctrl+=")
	app.Settle()
	var current float64
	app.Post(func() { current = float64(tb.ref.FontSize()) })
	app.Settle()
	if current != 14 {
		t.Fatalf("current terminal font size = %v, want 14 after ctrl+=", current)
	}
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	actionIcon, _ := radialDrawnIconSizes(t, app)
	if want := math.Ceil(1.8 * current); !closeFloat(actionIcon, want) {
		t.Fatalf("action icon = %v, want %v from the current terminal font", actionIcon, want)
	}
	foundLabel := false
	for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
		if op.Kind == core.DrawFillText && op.Text != "" {
			foundLabel = true
			if !closeFloat(float64(op.Font.Size), current) {
				t.Fatalf("label font size = %v, want current terminal size %v", op.Font.Size, current)
			}
		}
	}
	if !foundLabel {
		t.Fatal("the one-action radial menu did not draw its label")
	}
}

func TestRadialOverlayFallsBackToConfiguredFontSize(t *testing.T) {
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleRadial
	cfg.RadialSize = 280
	cfg.RadialPadding = 19
	cfg.Font.Size = 16
	cfg.MenuItems = []string{"new-tab"}
	a := New(Options{Config: cfg, Open: func(o terminal.Options) (Session, error) {
		return &fakeSession{lastOpt: o}, nil
	}})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.cx = cx
		a.rev = core.NewSignal(cx, 0)
		a.menuOpen = core.NewSignal(cx, true)
		return a.radialOverlay(cx, &tab{}, core.Point{X: 600, Y: 400})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	actionIcon, closeIcon := radialDrawnIconSizes(t, app)
	if !closeFloat(actionIcon, 29) || !closeFloat(closeIcon, 24.65) {
		t.Fatalf("action/close icons = %v/%v, want 29/24.65 from configured 16-point text", actionIcon, closeIcon)
	}
	layout := newRadialLayoutWithMetrics(core.Point{X: 600, Y: 400}, 1, 280, 16, 19)
	content := layout.Sectors[0].Content
	wantIcon := radialPoint{X: content.X - layout.IconSize/2, Y: content.Y - layout.IconTop}
	for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
		if op.Kind == core.DrawTranslate {
			got := radialPoint{X: float64(op.X), Y: float64(op.Y)}
			if !closeFloat(got.X, wantIcon.X) || !closeFloat(got.Y, wantIcon.Y) {
				t.Fatalf("icon origin = %+v, want %+v with padding 19", got, wantIcon)
			}
			break
		}
	}
}

func TestFitRadialTextShowsWholeOrHides(t *testing.T) {
	measure := func(text string) float64 { return float64(utf8.RuneCountInString(text)) * 13 }
	for _, tc := range []struct {
		name  string
		text  string
		width float64
		want  string
	}{
		{name: "short", text: "复制", width: 40, want: "复制"},
		{name: "exact", text: "复制", width: 26, want: "复制"},
		{name: "too narrow", text: "还原字号", width: 40},
		{name: "minimum", text: "复制", width: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fitRadialText(tc.text, tc.width, measure); got != tc.want {
				t.Fatalf("fitRadialText(%q, %v) = %q, want %q", tc.text, tc.width, got, tc.want)
			}
		})
	}
}

func TestRadialHitUsesDisplayedPolygonsAndCenter(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 300, Y: 300}, 4, 400)
	offsets := make([]radialPoint, 4)
	for i := range offsets {
		offsets[i] = radialPoint{X: 30, Y: 20}
	}
	center := hitRadial(layout, offsets, nil, radialDisplayCenter(layout, offsets))
	if !center.Close || center.Action != -1 || center.Outside {
		t.Fatalf("center hit = %+v", center)
	}
	moved := translatedRadialPolygon(layout.Sectors[0].Polygon, offsets[0])
	point := radialPolygonCentroid(moved)
	hit := hitRadial(layout, offsets, nil, point)
	if hit.Action != 0 || hit.Close || hit.Outside {
		t.Fatalf("moved sector hit = %+v at %+v", hit, point)
	}
	outside := hitRadial(layout, offsets, nil, radialPoint{X: 2, Y: 2})
	if !outside.Outside {
		t.Fatalf("outside hit = %+v", outside)
	}
}

func TestRadialPolygonTranslationDoesNotChangeShape(t *testing.T) {
	layout := newRadialLayout(core.Point{X: 400, Y: 300}, 10, 280)
	offset := radialPoint{X: 17, Y: -9}
	for _, sector := range layout.Sectors {
		moved := translatedRadialPolygon(sector.Polygon, offset)
		for i := range sector.Polygon {
			delta := radialPoint{X: moved[i].X - sector.Polygon[i].X, Y: moved[i].Y - sector.Polygon[i].Y}
			if !closeFloat(delta.X, offset.X) || !closeFloat(delta.Y, offset.Y) {
				t.Fatalf("translation changed vertex %d: %+v", i, delta)
			}
		}
	}
	if reflect.DeepEqual(layout.Sectors[0].Polygon, layout.Sectors[1].Polygon) {
		t.Fatal("distinct sectors share the same polygon")
	}
}

func assertRadialInside(t *testing.T, layout radialLayout, offsets []radialPoint, window core.Size) {
	t.Helper()
	for i, sector := range layout.Sectors {
		for _, p := range translatedRadialPolygon(sector.Polygon, offsets[i]) {
			if p.X < -0.01 || p.Y < -0.01 || p.X > float64(window.Width)+0.01 || p.Y > float64(window.Height)+0.01 {
				t.Fatalf("sector %d vertex %+v violates the window bounds %+v", i, p, window)
			}
		}
	}
}

func TestRadialWindowLayoutEdgesCornersAndDeterminism(t *testing.T) {
	window := core.Size{Width: 1200, Height: 800}
	origins := []core.Point{
		{X: 600, Y: 208}, {X: 600, Y: 592}, {X: 208, Y: 400}, {X: 992, Y: 400},
		{X: 208, Y: 208}, {X: 992, Y: 208}, {X: 208, Y: 592}, {X: 992, Y: 592},
		{X: 0, Y: 400}, {X: 1200, Y: 400}, {X: 600, Y: 0}, {X: 600, Y: 800},
		{X: 0, Y: 0}, {X: 1200, Y: 0}, {X: 0, Y: 800}, {X: 1200, Y: 800},
		{X: 12, Y: 400}, {X: 1188, Y: 400}, {X: 12, Y: 12}, {X: 1188, Y: 788},
	}
	for _, origin := range origins {
		for _, count := range []int{1, 2, 4, 10} {
			layout := newRadialLayoutInWindow(origin, count, 400, window)
			second := newRadialLayoutInWindow(origin, count, 400, window)
			if !reflect.DeepEqual(layout, second) {
				t.Fatalf("origin %+v with %d actions is not deterministic", origin, count)
			}
			if layout.Center != radialFromCore(origin) {
				t.Fatalf("origin %+v changed the requested center to %+v", origin, layout.Center)
			}
			offsets := make([]radialPoint, len(layout.Sectors))
			assertRadialInside(t, layout, offsets, window)
			for i, sector := range layout.Sectors {
				if hit := hitRadial(layout, offsets, nil, sector.Content); hit.Action != i {
					t.Fatalf("origin %+v, action %d hit = %+v", origin, i, hit)
				}
			}
		}
	}
}

func TestRadialWindowLayoutLeavesComfortableLayoutUntouched(t *testing.T) {
	origin := core.Point{X: 600, Y: 400}
	layout := newRadialLayoutInWindow(origin, 10, 400, core.Size{Width: 1200, Height: 800})
	if !layout.FullCircle || !reflect.DeepEqual(layout, newRadialLayout(origin, 10, 400)) {
		t.Fatal("ample space changed the full-circle layout")
	}
}

func TestRadialWindowLayoutChangesAnglesContinuously(t *testing.T) {
	window := core.Size{Width: 1200, Height: 800}
	atEdge := newRadialLayoutInWindow(core.Point{X: 0, Y: 400}, 10, 400, window)
	nearEdge := newRadialLayoutInWindow(core.Point{X: 12, Y: 400}, 10, 400, window)
	comfortable := newRadialLayoutInWindow(core.Point{X: 240, Y: 400}, 10, 400, window)
	edgeSpan, nearSpan := radialContentSpan(atEdge), radialContentSpan(nearEdge)
	if !closeFloat(edgeSpan, math.Pi) || nearSpan <= edgeSpan || nearSpan >= 2*math.Pi {
		t.Fatalf("edge span %v, nearby span %v; want a continuous transition", edgeSpan, nearSpan)
	}
	if !comfortable.FullCircle {
		t.Fatal("a circle with enough room should not lose any angles")
	}
}

func TestRadialWindowLayoutTinyWindowKeepsFullDisk(t *testing.T) {
	window := core.Size{Width: 180, Height: 140}
	origin := core.Point{X: 90, Y: 70}
	layout := newRadialLayoutInWindow(origin, 10, 560, window)
	if !layout.FullCircle || layout.Center != (radialPoint{X: 90, Y: 70}) {
		t.Fatalf("tiny-window layout = %+v", layout)
	}
	if !reflect.DeepEqual(layout, newRadialLayout(origin, 10, 560)) {
		t.Fatal("tiny-window fallback changed the keyboard-accessible full disk")
	}
}

func radialContentSpan(layout radialLayout) float64 {
	if len(layout.Sectors) < 2 {
		return 0
	}
	first := layout.Sectors[0]
	last := layout.Sectors[len(layout.Sectors)-1]
	firstMid := (first.Start + first.End) / 2
	lastMid := (last.Start + last.End) / 2
	step := (lastMid - firstMid) / float64(len(layout.Sectors)-1)
	return lastMid - firstMid + step
}

func TestRadialWindowLayoutUsesHalfAndQuarterCircles(t *testing.T) {
	window := core.Size{Width: 1200, Height: 800}
	for _, tc := range []struct {
		name   string
		origin core.Point
		span   float64
		middle float64
	}{
		{name: "left edge", origin: core.Point{X: 0, Y: 400}, span: math.Pi, middle: 0},
		{name: "right edge", origin: core.Point{X: 1200, Y: 400}, span: math.Pi, middle: math.Pi},
		{name: "top edge", origin: core.Point{X: 600, Y: 0}, span: math.Pi, middle: math.Pi / 2},
		{name: "bottom edge", origin: core.Point{X: 600, Y: 800}, span: math.Pi, middle: -math.Pi / 2},
		{name: "top left corner", origin: core.Point{X: 0, Y: 0}, span: math.Pi / 2, middle: math.Pi / 4},
		{name: "top right corner", origin: core.Point{X: 1200, Y: 0}, span: math.Pi / 2, middle: 3 * math.Pi / 4},
		{name: "bottom left corner", origin: core.Point{X: 0, Y: 800}, span: math.Pi / 2, middle: -math.Pi / 4},
		{name: "bottom right corner", origin: core.Point{X: 1200, Y: 800}, span: math.Pi / 2, middle: -3 * math.Pi / 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var motion *radialMotion
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				layout := newRadialLayout(tc.origin, 10, 400)
				value := core.NewSignalFunc(cx, make([]radialPoint, 10), nil)
				motion = newRadialMotion(cx, value, layout)
				motion.Resize(window)
				return core.Canvas{Draw: func(d *core.Drawing, size core.Size) { value.Get() }}
			})
			app.Settle()
			if got := radialContentSpan(motion.layout); math.Abs(got-tc.span) > 0.0001 {
				t.Fatalf("visible arc = %v degrees, want %v", got*180/math.Pi, tc.span*180/math.Pi)
			}
			first := motion.layout.Sectors[0]
			last := motion.layout.Sectors[len(motion.layout.Sectors)-1]
			middle := ((first.Start+first.End)/2 + (last.Start+last.End)/2) / 2
			if math.Abs(middle-tc.middle) > 0.0001 {
				t.Fatalf("arc middle = %v degrees, want %v", middle*180/math.Pi, tc.middle*180/math.Pi)
			}
			if motion.layout.Center != radialFromCore(tc.origin) {
				t.Fatalf("center moved to %+v", motion.layout.Center)
			}
			offsets := motion.Offsets()
			for i, offset := range offsets {
				if offset != (radialPoint{}) {
					t.Errorf("sector %d is translated by %+v instead of using a visible angle", i, offset)
				}
			}
			if hit := hitRadial(motion.layout, offsets, nil, motion.layout.Center); !hit.Close {
				t.Fatalf("original click no longer hits the center close button: %+v", hit)
			}
			assertRadialInside(t, motion.layout, offsets, window)
		})
	}
}

func TestRadialSingleActionAtEdgeUsesPartialSector(t *testing.T) {
	window := core.Size{Width: 1200, Height: 800}
	layout := newRadialLayoutInWindow(core.Point{X: 0, Y: 400}, 1, 400, window)
	if layout.FullCircle {
		t.Fatal("one action at an edge kept the overflowing full ring")
	}
	sector := layout.Sectors[0]
	if got, want := sector.End-sector.Start, math.Pi-2*math.Pi/180; math.Abs(got-want) > 0.0001 {
		t.Fatalf("single-action sector span = %v, want %v", got, want)
	}
	if len(sector.Polygon) < 4 {
		t.Fatalf("single-action sector has %d vertices", len(sector.Polygon))
	}
	if hit := hitRadial(layout, make([]radialPoint, 1), nil, sector.Content); hit.Action != 0 {
		t.Fatalf("single-action hit = %+v", hit)
	}
}

func startRadialUI(t *testing.T) (*App, *nsgotest.App) {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleRadial
	cfg.MenuItems = config.AllMenuItems()
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	return a, app
}

// A new installation opens the radial menu with only the four default actions.
func TestDefaultMenuIsRadialWithFourActions(t *testing.T) {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	defaults := config.DefaultMenuItems()
	for _, id := range defaults {
		app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-" + id) })
	}
	for _, id := range config.AllMenuItems() {
		if !menuIDVisible(defaults, id) && app.Exists("id:germ-menu-"+id) {
			t.Errorf("default menu shows %s", id)
		}
	}
}

func canvasNodeCenter(t *testing.T, app *nsgotest.App, id string) core.Point {
	t.Helper()
	view := app.Find("id:" + id)
	if view.Node == nil {
		t.Fatalf("%s is not a canvas node", id)
	}
	bounds := view.Node.Bounds
	return core.Point{X: bounds.Origin.X + bounds.Size.Width/2, Y: bounds.Origin.Y + bounds.Size.Height/2}
}

func drawingTexts(app *nsgotest.App) []string {
	view := app.Find("id:germ-menu-canvas")
	out := make([]string, 0, len(view.Drawing.Ops))
	for _, op := range view.Drawing.Ops {
		if op.Text != "" {
			out = append(out, op.Text)
		}
	}
	return out
}

func hasDrawingText(app *nsgotest.App, text string) bool {
	for _, candidate := range drawingTexts(app) {
		if candidate == text {
			return true
		}
	}
	return false
}

func radialSurfaceFills(t *testing.T, app *nsgotest.App) []core.Color {
	t.Helper()
	var recorded []core.Color
	for _, op := range app.Find("id:germ-menu-canvas").Drawing.Ops {
		if op.Kind.String() == "DrawFillColor" {
			recorded = append(recorded, op.Color)
		}
	}
	sectors := len(config.AllMenuItems())
	// The center records its base and hover colors separately when hovered.
	if len(recorded) != 2*sectors+2 && len(recorded) != 2*sectors+3 {
		t.Fatalf("recorded %d fill colors, want %d or %d", len(recorded), 2*sectors+2, 2*sectors+3)
	}
	fills := make([]core.Color, 0, sectors+1)
	for i := 0; i < 2*sectors; i += 2 {
		fills = append(fills, recorded[i])
	}
	return append(fills, recorded[len(recorded)-2])
}

func TestRadialHoverAndPressedFillsStayOpaque(t *testing.T) {
	a, app := startRadialUI(t)
	var palette ui.Palette
	app.Post(func() { palette = ui.ColorsOf(a.cx).Now() })
	app.Settle()
	assertOpaque := func(state string) []core.Color {
		t.Helper()
		fills := radialSurfaceFills(t, app)
		for i, fill := range fills {
			if _, _, _, alpha := fill.Components(); alpha != 1 {
				t.Fatalf("%s fill %d = %08x, alpha %.3f; terminal shows through", state, i, uint32(fill), alpha)
			}
		}
		return fills
	}
	if got := assertOpaque("initial center hover")[len(config.AllMenuItems())]; got != palette.Hover.Over(palette.Raised) {
		t.Fatalf("center hover = %08x, want lightly mixed opaque color %08x", uint32(got), uint32(palette.Hover.Over(palette.Raised)))
	}
	point := canvasNodeCenter(t, app, "germ-menu-new-tab")
	app.HoverAt("id:germ-menu-canvas", point)
	app.Settle()
	fills := assertOpaque("sector hover")
	if got, want := fills[len(fills)-2], palette.Hover.Over(palette.Surface); got != want {
		t.Fatalf("sector hover = %08x, want lightly mixed opaque color %08x", uint32(got), uint32(want))
	}
	app.MouseDownAt("id:germ-menu-canvas", point, core.MouseButtonLeft)
	app.Settle()
	fills = assertOpaque("sector pressed")
	if got, want := fills[len(fills)-2], palette.Pressed.Over(palette.Surface); got != want {
		t.Fatalf("sector pressed = %08x, want lightly mixed opaque color %08x", uint32(got), uint32(want))
	}
	app.MouseUpAt("id:germ-menu-canvas", point, core.MouseButtonLeft)
	app.Settle()
	if app.Exists("id:germ-menu-canvas") {
		app.Press("id:germ-menu-close")
		app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
	}
}

func TestRadialCanvasNodesAndCenterClose(t *testing.T) {
	a, app := startRadialUI(t)
	for _, id := range config.AllMenuItems() {
		view := app.Find("id:germ-menu-" + id)
		if view.Node == nil || view.Node.Role != core.RoleMenuItem || view.Node.Label == "" {
			t.Errorf("%s has invalid accessibility node %+v", id, view.Node)
		}
	}
	closeNode := app.Find("id:germ-menu-close")
	if closeNode.Node.Role != core.RoleButton || closeNode.Node.Label != "Close menu" {
		t.Fatalf("close node = %+v", closeNode.Node)
	}
	app.Press("id:germ-menu-close")
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
	if a.menuIsOpen() {
		t.Fatal("center close left the menu open")
	}
}

func TestRadialOutsideAndDisabledClicks(t *testing.T) {
	a, app := startRadialUI(t)
	app.PressAt("id:germ-menu-canvas", core.Point{X: 2, Y: 2})
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-copy") })
	if app.Enabled("id:germ-menu-copy") {
		t.Fatal("copy should be disabled without a selection")
	}
	app.PressAt("id:germ-menu-canvas", canvasNodeCenter(t, app, "germ-menu-copy"))
	app.Settle()
	if !a.menuIsOpen() || !app.Exists("id:germ-menu-canvas") {
		t.Fatal("a disabled action closed the menu")
	}
}

func TestRadialArrowTabEnterAndSpace(t *testing.T) {
	a, app := startRadialUI(t)
	app.Focus("id:germ-menu-input")
	if !app.Find("id:germ-menu-close").Node.Selected {
		t.Fatal("the center is not the initial Tab stop")
	}
	app.Key("down")
	// A key event can land a pass after the press returns on a loaded
	// machine, so wait for its effect rather than read it at once.
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:germ-menu-new-tab").Node.Selected })
	for range config.AllMenuItems() {
		app.Key("right")
	}
	if !app.Find("id:germ-menu-new-tab").Node.Selected {
		t.Fatal("arrow keys did not wrap through all actions")
	}
	app.Key("tab")
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:germ-menu-close-tab").Node.Selected })
	app.Key("shift+tab")
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:germ-menu-new-tab").Node.Selected })
	app.Key("enter")
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:tab-1") })
	if a.menuIsOpen() {
		t.Fatal("Enter did not run and close")
	}

	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	app.Focus("id:germ-menu-input")
	app.Key("space")
	app.WaitForGone("id:germ-menu-canvas", 2*time.Second)
}

func TestRadialHoverAndKeyboardFocusHaveNoTooltip(t *testing.T) {
	_, app := startRadialUI(t)
	if got := app.Find("id:germ-menu-new-tab").Node.Hint; got != "ctrl+shift+t" {
		t.Fatalf("accessible shortcut hint = %q", got)
	}
	if hasDrawingText(app, "ctrl+shift+t") {
		t.Fatal("shortcut is visible before hover")
	}
	app.HoverAt("id:germ-menu-canvas", canvasNodeCenter(t, app, "germ-menu-new-tab"))
	app.Settle()
	if hasDrawingText(app, "ctrl+shift+t") {
		t.Fatal("hover showed a shortcut tooltip")
	}
	app.Focus("id:germ-menu-input")
	app.Key("shift+tab")
	app.Settle()
	if got := app.Find("id:germ-menu-close").Node.Hint; got != "Esc" {
		t.Fatalf("accessible close hint = %q", got)
	}
	if hasDrawingText(app, "Close menu") || hasDrawingText(app, "Esc") {
		t.Fatal("keyboard focus showed a tooltip")
	}
}

func TestRadialTinyWindowKeepsEveryActionKeyboardReachable(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	cfg := config.Default()
	cfg.MenuStyle, cfg.RadialSize = config.MenuStyleRadial, 560
	cfg.MenuItems = config.AllMenuItems()
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(180, 140))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-radial") })
	app.Focus("id:germ-menu-input")
	for i, id := range config.AllMenuItems() {
		app.Key("down")
		if !app.Find("id:germ-menu-" + id).Node.Selected {
			t.Fatalf("action %d %s is not keyboard reachable", i, id)
		}
	}
	app.Key("escape")
	app.WaitForGone("id:germ-menu-radial", 2*time.Second)
}

func startRadialOverlayForMotion(t *testing.T) (*App, *nsgotest.App) {
	t.Helper()
	cfg := config.Default()
	cfg.MenuItems = config.AllMenuItems()
	a := New(Options{Config: cfg, Open: func(o terminal.Options) (Session, error) {
		return &fakeSession{lastOpt: o}, nil
	}})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.cx = cx
		a.rev = core.NewSignal(cx, 0)
		a.menuOpen = core.NewSignal(cx, true)
		return a.radialOverlay(cx, &tab{}, core.Point{X: 12, Y: 12})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 800))
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-canvas") })
	return a, app
}

func TestRadialEdgeLayoutImmediatelyPlacesHitTargets(t *testing.T) {
	a, app := startRadialOverlayForMotion(t)
	before := app.Find("id:germ-menu-new-tab").Node.Bounds
	app.Advance(50 * time.Millisecond)
	after := app.Find("id:germ-menu-new-tab").Node.Bounds
	if before != after {
		t.Fatal("the fixed-center edge layout moved after being placed")
	}
	layout := newRadialLayoutInWindow(core.Point{X: 12, Y: 12}, 10, 400, core.Size{Width: 1200, Height: 800})
	point := radialToCore(layout.Sectors[0].Content)
	app.PressAt("id:germ-menu-canvas", point)
	app.WaitUntil(2*time.Second, func() bool {
		sessions, _ := a.snapshot()
		return len(sessions) == 1 && !a.menuIsOpen()
	})
}

func TestRadialMotionResizeIsImmediateAndStable(t *testing.T) {
	var motion *radialMotion
	draws := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		layout := newRadialLayoutWithMetrics(core.Point{X: 12, Y: 12}, 10, 437, 32, 19)
		value := core.NewSignalFunc(cx, make([]radialPoint, 10), nil)
		motion = newRadialMotion(cx, value, layout)
		motion.Resize(core.Size{Width: 1200, Height: 800})
		return core.Canvas{
			TestID: "motion-probe", Style: core.Style{Width: core.Pt(1200), Height: core.Pt(800)},
			Draw: func(d *core.Drawing, size core.Size) { value.Get(); draws++ },
		}
	})
	app.Settle()
	before := draws
	app.Advance(50 * time.Millisecond)
	app.Settle()
	if draws != before {
		t.Fatal("static edge placement kept producing animation frames")
	}
	app.Post(func() { motion.Resize(core.Size{Width: 800, Height: 600}) })
	app.Settle()
	origin := core.Point{X: 12, Y: 12}
	size := core.Size{Width: 800, Height: 600}
	wantLayout := newRadialLayoutInWindowWithMetrics(origin, 10, 437, 32, 19, size)
	wantOffsets := make([]radialPoint, 10)
	if got := motion.Offsets(); !reflect.DeepEqual(got, wantOffsets) {
		t.Fatalf("resize offsets = %+v, want zeros", got)
	}
	if !reflect.DeepEqual(motion.layout, wantLayout) {
		t.Fatal("resize did not preserve the current font and user minimum diameter")
	}
	if motion.layout.TextSize != 32 || motion.layout.IconSize != 40 || motion.layout.Padding != 19 ||
		motion.layout.MinimumDiameter != 437 || motion.layout.Diameter != 437 {
		t.Fatalf("resize lost font or padding metrics: %+v", motion.layout)
	}
	app.Post(motion.Stop)
	app.Settle()
	motion.Resize(core.Size{Width: 640, Height: 480})
	if !motion.stopped || !reflect.DeepEqual(motion.Offsets(), wantOffsets) || !reflect.DeepEqual(motion.layout, wantLayout) {
		t.Fatal("Stop did not leave the last visible arc undisturbed")
	}
}
