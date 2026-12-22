package app

import (
	"image"
	"math"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/mengzhuo/germ/internal/config"
)

func closeRadial(a, b float64) bool { return math.Abs(a-b) < 0.001 }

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

func radialPolygonCenter(layout radialLayout, i int) radialPoint {
	var out radialPoint
	for _, p := range layout.Sectors[i].Polygon {
		out.X += p.X
		out.Y += p.Y
	}
	n := float64(len(layout.Sectors[i].Polygon))
	return radialPoint{X: out.X / n, Y: out.Y / n}
}

func TestGioRadialGeometryEqualSectorsAndClipping(t *testing.T) {
	layout := newRadialLayoutWithMetrics(radialPoint{X: 600, Y: 400}, 4, 400, 13, config.RadialPaddingDefault)
	if len(layout.Sectors) != 4 || !layout.FullCircle {
		t.Fatalf("layout = %+v", layout)
	}
	if first := layout.Sectors[0].Content; !closeRadial(first.X, 600) || first.Y >= 400 {
		t.Fatalf("first sector content = %+v, want straight up", first)
	}
	span := layout.Sectors[0].End - layout.Sectors[0].Start
	previous := -math.Pi / 2
	for i, sector := range layout.Sectors {
		if !closeRadial(sector.End-sector.Start, span) {
			t.Fatalf("sector %d span = %v, want %v", i, sector.End-sector.Start, span)
		}
		angle := math.Atan2(sector.Content.Y-400, sector.Content.X-600)
		if angle < -math.Pi/2 {
			angle += 2 * math.Pi
		}
		if i > 0 && angle <= previous {
			t.Fatalf("sector %d angle %v after %v, want clockwise", i, angle, previous)
		}
		previous = angle
	}

	// Near an edge only the angles visible inside the window survive; the click
	// stays the center (no panning/scaling).
	const w, h = 1200.0, 800.0
	for _, tc := range []struct {
		name   string
		x, y   float64
		span   float64
		middle float64
	}{
		{"left edge", 0, 400, math.Pi, 0},
		{"right edge", w, 400, math.Pi, math.Pi},
		{"top edge", 600, 0, math.Pi, math.Pi / 2},
		{"bottom edge", 600, h, math.Pi, -math.Pi / 2},
		{"top left corner", 0, 0, math.Pi / 2, math.Pi / 4},
		{"bottom right corner", w, h, math.Pi / 2, -3 * math.Pi / 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clipped := newRadialLayoutInWindowWithMetrics(radialPoint{X: tc.x, Y: tc.y}, 10, 400, 13, config.RadialPaddingDefault, w, h)
			if clipped.FullCircle || clipped.Center != (radialPoint{X: tc.x, Y: tc.y}) {
				t.Fatalf("clipped layout center/full = %+v/%v", clipped.Center, clipped.FullCircle)
			}
			if got := radialContentSpan(clipped); math.Abs(got-tc.span) > 0.0001 {
				t.Fatalf("visible arc = %v deg, want %v deg", got*180/math.Pi, tc.span*180/math.Pi)
			}
			first, last := clipped.Sectors[0], clipped.Sectors[len(clipped.Sectors)-1]
			middle := ((first.Start+first.End)/2 + (last.Start+last.End)/2) / 2
			if math.Abs(middle-tc.middle) > 0.0001 {
				t.Fatalf("arc middle = %v deg, want %v deg", middle*180/math.Pi, tc.middle*180/math.Pi)
			}
			for i := range clipped.Sectors {
				for _, q := range clipped.Sectors[i].Polygon {
					if q.X < -0.01 || q.Y < -0.01 || q.X > w+0.01 || q.Y > h+0.01 {
						t.Fatalf("sector %d vertex %+v is outside the window", i, q)
					}
				}
				if got := hitRadial(clipped, nil, clipped.Sectors[i].Content); got.Action != i {
					t.Fatalf("sector %d content hit = %+v", i, got)
				}
			}
			if got := hitRadial(clipped, nil, clipped.Center); !got.Close {
				t.Fatalf("click origin no longer hits center close: %+v", got)
			}
		})
	}

	// A comfortable click uses the unmodified full-circle layout.
	full := newRadialLayoutInWindowWithMetrics(radialPoint{X: 300, Y: 400}, 10, 400, 13, config.RadialPaddingDefault, 1200, 800)
	if !full.FullCircle {
		t.Fatal("comfortable click unexpectedly clipped the disk")
	}
}

func TestGioRadialHitAndFit(t *testing.T) {
	layout := newRadialLayoutWithMetrics(radialPoint{X: 300, Y: 300}, 4, 400, 13, config.RadialPaddingDefault)
	if got := hitRadial(layout, nil, layout.Center); !got.Close || got.Action != -1 || got.Outside {
		t.Fatalf("center hit = %+v", got)
	}
	for i := range layout.Sectors {
		if got := hitRadial(layout, nil, radialPolygonCenter(layout, i)); got.Action != i || got.Close || got.Outside {
			t.Fatalf("sector %d hit = %+v", i, got)
		}
	}
	if got := hitRadial(layout, nil, radialPoint{X: 2, Y: 2}); !got.Outside {
		t.Fatalf("outside hit = %+v", got)
	}
	measure := func(s string) float64 { return float64(len(s)) }
	if got := fitRadialText("Copy", 4, measure); got != "Copy" {
		t.Fatalf("fitRadialText showing a fitting label = %q, want Copy", got)
	}
	if got := fitRadialText("Copy", 3, measure); got != "" {
		t.Fatalf("fitRadialText hid a non-fitting label as %q, want empty", got)
	}
}

func gioRadialTestGTX(st *gioState) layout.Context {
	return layout.Context{Ops: &st.ops, Constraints: layout.Exact(image.Pt(1200, 800)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
}

func TestGioRadialMenuOpenHoverClickAndKeys(t *testing.T) {
	st, _ := newGioInputHarness(t)
	st.a.cfg.MenuStyle = config.MenuStyleRadial
	st.a.cfg.MenuItems = []string{"copy", "paste", "select-all", "clear"}
	st.a.cfg.Font.Size = 13
	st.a.cfg.RadialSize = 230
	st.a.cfg.RadialPadding = 8
	st.menuX, st.menuY = 600, 400
	st.openGioMenu()
	if !st.menuRadial || !st.menuOpen || st.menuSel != radialFocusClose {
		t.Fatalf("open radial: radial=%v open=%v sel=%d", st.menuRadial, st.menuOpen, st.menuSel)
	}
	gtx := gioRadialTestGTX(st)
	layout := st.gioRadialMenuLayout(gtx)
	if len(layout.Sectors) != 4 || st.menuSel != radialFocusClose {
		t.Fatalf("radial layout has %d sectors or active=%d", len(layout.Sectors), st.menuSel)
	}
	// Hover a sector and verify the shared selection follows the painted region.
	for i, a := range st.menuActions {
		if a.id != "copy" {
			continue
		}
		pt := radialPolygonCenter(layout, i)
		st.hoverGioRadialMenu(gtx, image.Pt(int(pt.X), int(pt.Y)))
		if st.menuSel != i {
			t.Fatalf("hover selected %d, want copy index %d", st.menuSel, i)
		}
		// Copy is disabled without a selection; pressing it leaves the menu open.
		st.pressGioRadialMenu(gtx, image.Pt(int(pt.X), int(pt.Y)))
		if !st.menuOpen {
			t.Fatal("pressing a disabled sector closed the menu")
		}
	}
	// Center is the close button.
	st.pressGioRadialMenu(gtx, image.Pt(600, 400))
	if st.menuOpen {
		t.Fatal("center close did not close the radial menu")
	}

	st.openGioMenu()
	st.gioRadialKey("down", false, gtx)
	if st.menuSel != 0 {
		t.Fatalf("Down from close selected %d, want 0", st.menuSel)
	}
	st.gioRadialKey("up", false, gtx)
	if st.menuSel != -1 && st.menuSel != 3 {
		t.Fatalf("Up selected %d", st.menuSel)
	}
	// Tab wraps through the center close button as the old radial menu did.
	st.menuSel = 3
	st.gioRadialKey("tab", false, gtx)
	if st.menuSel != radialFocusClose {
		t.Fatalf("Tab from last action selected %d, want close", st.menuSel)
	}
	st.gioRadialKey("tab", false, gtx)
	if st.menuSel != 0 {
		t.Fatalf("Tab from close selected %d, want first action", st.menuSel)
	}
	st.gioRadialKey("escape", false, gtx)
	if st.menuOpen {
		t.Fatal("Escape did not close the radial menu")
	}

	// Pressing a sector runs the action and closes the radial menu.
	st.openGioMenu()
	layout = st.gioRadialMenuLayout(gtx)
	var target int = -1
	for i, a := range st.menuActions {
		if a.id == "select-all" {
			target = i
		}
	}
	if target < 0 {
		t.Fatal("select-all not in menu")
	}
	pt := radialPolygonCenter(layout, target)
	st.pressGioRadialMenu(gtx, image.Pt(int(pt.X), int(pt.Y)))
	if st.menuOpen {
		t.Fatal("pressing an enabled radial sector left the menu open")
	}
}

// TestGioRadialTextFitsClippedSector is the regression for labels crossing a
// wedge border after an edge-clipped menu redistributes its actions. The
// old chord estimate used textRadius; the label anchor sits at Content.
func TestGioRadialTextFitsClippedSector(t *testing.T) {
	layout := newRadialLayoutInWindowWithMetrics(radialPoint{X: 1159, Y: 106}, 4, 140, 14, 0, 1180, 760)
	if layout.FullCircle {
		t.Fatal("expected an edge-clipped layout")
	}
	// The 2-character CJK labels measure 28 by 19 with this configuration.
	sz := image.Pt(28, 19)
	fits := 0
	for i := range layout.Sectors {
		if radialTextFits(layout.Sectors[i], layout, sz) {
			fits++
		}
	}
	if fits != 1 {
		t.Fatalf("labels fitting the clipped 140px menu = %d, want only the bottom sector", fits)
	}
	// The ordinary 230px menu still shows every label.
	full := newRadialLayoutWithMetrics(radialPoint{X: 300, Y: 300}, 4, 230, 13, config.RadialPaddingDefault)
	for i := range full.Sectors {
		if !radialTextFits(full.Sectors[i], full, image.Pt(26, 18)) {
			t.Errorf("default-menu sector %d rejected a normal label", i)
		}
	}
}
