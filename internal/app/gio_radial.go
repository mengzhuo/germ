package app

// The Gio radial context menu: an annular action disk centered on the click.
// Geometry and labels come from the old NSGo implementation; hit testing uses
// the same geometry that is painted, so the center close button and every
// visible sector are clickable.

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	radialFocusOutside = -2
	radialFocusClose   = -1
)

func (st *gioState) gioRadialFontSp() float64 {
	fs := st.a.config().Font.Size
	if fs <= 0 || math.IsNaN(fs) || math.IsInf(fs, 0) {
		fs = radialDefaultTextSize
	}
	return fs
}

// gioRadialMenuLayout uses the same metrics as the renderer: config values are
// dp, the terminal font size is sp, and pointer geometry is in device pixels.
func (st *gioState) gioRadialMenuLayout(gtx layout.Context) radialLayout {
	cfg := st.a.config()
	fontSp := st.gioRadialFontSp()
	fontPx := float64(gtx.Sp(unit.Sp(float32(fontSp))))
	if fontPx <= 0 {
		fontPx = float64(gtx.Sp(unit.Sp(radialDefaultTextSize)))
	}
	scale := float64(gtx.Dp(unit.Dp(1)))
	size := gtx.Constraints.Max
	return newRadialLayoutInWindowWithMetrics(
		radialPoint{X: float64(st.menuX), Y: float64(st.menuY)},
		len(st.menuActions), cfg.RadialSize*scale, fontPx, cfg.RadialPadding*scale,
		float64(size.X), float64(size.Y),
	)
}

func (st *gioState) gioRadialHit(gtx layout.Context, x, y float64) radialHit {
	layout := st.gioRadialMenuLayout(gtx)
	return hitRadial(layout, radialOrder(len(st.menuActions), st.menuSel), radialPoint{X: x, Y: y})
}

func (st *gioState) hoverGioRadialMenu(gtx layout.Context, pt image.Point) {
	hit := st.gioRadialHit(gtx, float64(pt.X), float64(pt.Y))
	switch {
	case hit.Close:
		st.menuSel = radialFocusClose
	case hit.Action >= 0:
		st.menuSel = hit.Action
	default:
		st.menuSel = radialFocusOutside
	}
}

// pressGioRadialMenu handles a press inside the radial overlay. Outside and
// center-close dismiss; a sector activates immediately (the old radial menu
// did not wait for release).
func (st *gioState) pressGioRadialMenu(gtx layout.Context, pt image.Point) {
	if !st.menuOpen || !st.menuRadial {
		return
	}
	hit := st.gioRadialHit(gtx, float64(pt.X), float64(pt.Y))
	switch {
	case hit.Close, hit.Outside:
		st.menuOpen = false
		st.menuSel = radialFocusOutside
	case hit.Action >= 0:
		if !st.menuDisabled(hit.Action) {
			st.activateGioMenu(hit.Action, gtx)
		}
	}
}

// gioRadialKey applies the old radial keyboard model: arrows move without
// crossing the close button, Tab includes it in the cycle, Enter/Space fire.
func (st *gioState) gioRadialKey(name string, shift bool, gtx layout.Context) {
	count := len(st.menuActions)
	if count == 0 {
		return
	}
	active := st.menuSel
	switch name {
	case "escape":
		st.menuOpen = false
	case "down", "right":
		if active < 0 {
			active = 0
		} else {
			active = (active + 1) % count
		}
		st.menuSel = active
	case "up", "left":
		if active < 0 {
			active = count - 1
		} else {
			active = (active - 1 + count) % count
		}
		st.menuSel = active
	case "tab":
		if shift {
			switch {
			case active == radialFocusClose:
				active = count - 1
			case active == 0:
				active = radialFocusClose
			case active > 0:
				active--
			}
		} else {
			switch {
			case active == radialFocusClose || active == radialFocusOutside:
				active = 0
			case active == count-1:
				active = radialFocusClose
			default:
				active++
			}
		}
		st.menuSel = active
	case "enter", "space":
		if active == radialFocusClose {
			st.menuOpen = false
			st.menuSel = radialFocusOutside
		} else if active >= 0 && active < count && !st.menuDisabled(active) {
			st.activateGioMenu(active, gtx)
		}
	}
}

func gioRadialPath(ops *op.Ops, layout radialLayout, index int) clip.PathSpec {
	poly := layout.Sectors[index].Polygon
	var p clip.Path
	p.Begin(ops)
	if len(poly) == 0 {
		return p.End()
	}
	p.MoveTo(f32.Pt(float32(poly[0].X), float32(poly[0].Y)))
	for _, q := range poly[1:] {
		p.LineTo(f32.Pt(float32(q.X), float32(q.Y)))
	}
	p.Close()
	if len(layout.Sectors) == 1 && layout.FullCircle {
		// The one-action full circle needs its center hole. Add the inner ring
		// in the opposite winding so Gio's non-zero fill leaves it empty.
		for j := 32; j >= 0; j-- {
			q := radialPolar(layout.Center, layout.InnerRadius, -float64(j)*2*math.Pi/32)
			pt := f32.Pt(float32(q.X), float32(q.Y))
			if j == 32 {
				p.MoveTo(pt)
			} else {
				p.LineTo(pt)
			}
		}
		p.Close()
	}
	return p.End()
}

// drawGioRadialMenu is the Gio radial presentation selected by menuStyle=radial.
func (st *gioState) drawGioRadialMenu(gtx layout.Context) {
	if !st.menuOpen || len(st.menuActions) == 0 {
		return
	}
	layout := st.gioRadialMenuLayout(gtx)
	st.menuRect = radialBounds(layout)
	t := st.gioColorsFor()
	fontSp := float32(st.gioRadialFontSp())
	lineW := float32(max(1.0, float64(gtx.Dp(unit.Dp(1)))))
	for _, index := range radialOrder(len(st.menuActions), st.menuSel) {
		action := st.menuActions[index]
		sector := layout.Sectors[index]
		path := gioRadialPath(gtx.Ops, layout, index)
		fill := t.overlay
		if index == st.menuSel {
			fill = t.accentSoft
		}
		paint.FillShape(gtx.Ops, fill, clip.Outline{Path: path}.Op())
		paint.FillShape(gtx.Ops, t.borderStrong, clip.Stroke{Path: path, Width: lineW}.Op())

		content := sector.Content
		disabled := st.menuDisabled(index)
		ink := t.text
		if disabled {
			ink = t.faint
		}
		iconSize := layout.IconSize
		iconRect := image.Rect(
			int(math.Round(content.X-iconSize/2)), int(math.Round(content.Y-layout.IconTop)),
			int(math.Round(content.X+iconSize/2)), int(math.Round(content.Y-layout.IconTop+iconSize)),
		)
		gioDrawRadialActionIcon(gtx.Ops, action.id, iconRect, ink)
		label := fitRadialText(action.text, sector.TextWidth, func(s string) float64 {
			return float64(gioMeasureText(gtx, st.th, fontSp, gfont.Normal, s, 1<<20, 1).X)
		})
		if label != "" {
			sz := gioMeasureText(gtx, st.th, fontSp, gfont.Normal, label, 1<<20, 1)
			// The chord estimate can be wider than the actual wedge at the
			// label anchor (especially after the arc is clipped at an edge).
			// A label that cannot be shown whole leaves the icon only, as the
			// radial-menu contract says; never draw text across a sector line.
			if radialTextFits(sector, layout, sz) {
				at := image.Pt(int(math.Round(content.X-float64(sz.X)/2)), int(math.Round(content.Y+layout.TextBaseline-float64(sz.Y)*0.80)))
				gioTextAt(gtx, st.th, label, at, 1<<20, fontSp, gfont.Normal, ink, 1)
			}
		}
	}

	center := layout.Center
	centerFill := t.raised
	if st.menuSel == radialFocusClose {
		centerFill = t.accentSoft
	}
	cr := image.Rect(int(math.Round(center.X-layout.CloseRadius)), int(math.Round(center.Y-layout.CloseRadius)), int(math.Round(center.X+layout.CloseRadius)), int(math.Round(center.Y+layout.CloseRadius)))
	gioFillCircle(gtx.Ops, cr, centerFill)
	gioStrokeCircle(gtx.Ops, cr, lineW, t.borderStrong)
	closeSize := layout.CloseIconSize
	closeRect := image.Rect(int(math.Round(center.X-closeSize/2)), int(math.Round(center.Y-closeSize/2)), int(math.Round(center.X+closeSize/2)), int(math.Round(center.Y+closeSize/2)))
	gioIconCross(gtx.Ops, closeRect, t.text, max(1.2, lineW))
}

// gioDrawRadialActionIcon draws a small line icon for each built-in action.
func gioDrawRadialActionIcon(ops *op.Ops, id string, r image.Rectangle, c color.NRGBA) {
	w := float32(max(1.2, float64(r.Dx())/13))
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	s := r.Dx()
	switch id {
	case "new-tab":
		gioIconPlus(ops, r, c, w)
	case "close-tab":
		gioIconCross(ops, r, c, w)
	case "copy":
		gioStrokeRound(ops, image.Rect(r.Min.X+s/10, r.Min.Y+s/10, r.Max.X-s/3, r.Max.Y-s/3), max(2, s/9), w, c)
		gioStrokeRound(ops, image.Rect(r.Min.X+s/3, r.Min.Y+s/3, r.Max.X-s/10, r.Max.Y-s/10), max(2, s/9), w, c)
	case "paste":
		gioStrokeRound(ops, image.Rect(r.Min.X+s/5, r.Min.Y+s/4, r.Max.X-s/5, r.Max.Y-s/10), max(2, s/10), w, c)
		gioFillRound(ops, image.Rect(cx-s/6, r.Min.Y, cx+s/6, r.Min.Y+s/4), max(1, s/14), c)
	case "select-all":
		gioStrokeRound(ops, image.Rect(r.Min.X+s/6, r.Min.Y+s/6, r.Max.X-s/6, r.Max.Y-s/6), max(2, s/10), w, c)
		gioLine(ops, float32(r.Min.X+s/2), float32(r.Min.Y+s*2/5), float32(r.Min.X+s*2/5), float32(r.Min.Y+s/2), w, c)
		gioLine(ops, float32(r.Min.X+s*2/5), float32(r.Min.Y+s/2), float32(r.Max.X-s/4), float32(r.Min.Y+s/3), w, c)
	case "clear":
		gioLine(ops, float32(r.Min.X+s/5), float32(r.Min.Y+s*2/3), float32(r.Max.X-s/4), float32(r.Min.Y+s/4), w, c)
		gioLine(ops, float32(r.Min.X+s/5), float32(r.Min.Y+s*2/3), float32(cx), float32(r.Max.Y-s/5), w, c)
		gioLine(ops, float32(cx), float32(r.Max.Y-s/5), float32(r.Max.X-s/9), float32(r.Max.Y-s/3), w, c)
	case "zoom-in", "zoom-out":
		d := s * 3 / 4
		mr := image.Rect(cx-d/2, cy-d/2, cx+d/2, cy+d/2)
		gioStrokeCircle(ops, mr, w, c)
		gioLine(ops, float32(cx-s/6), float32(cy), float32(cx+s/6), float32(cy), w, c)
		if id == "zoom-in" {
			gioLine(ops, float32(cx), float32(cy-s/6), float32(cx), float32(cy+s/6), w, c)
		}
		gioLine(ops, float32(cx+d*3/7), float32(cy+d*3/7), float32(r.Max.X-s/9), float32(r.Max.Y-s/9), w, c)
	case "zoom-reset":
		gioStrokeCircle(ops, image.Rect(r.Min.X+s/5, r.Min.Y+s/5, r.Max.X-s/5, r.Max.Y-s/5), w, c)
		gioLine(ops, float32(cx), float32(cy), float32(cx+s/5), float32(cy), w, c)
		gioLine(ops, float32(cx), float32(cy), float32(cx), float32(cy-s/5), w, c)
	case "settings":
		gioIconSliders(ops, r, c, w)
	default:
		gioFillCircle(ops, image.Rect(cx-s/8, cy-s/8, cx+s/8, cy+s/8), c)
	}
}
