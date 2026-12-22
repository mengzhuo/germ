package app

// Radial-menu geometry ported from the NSGo implementation: equal annular
// sectors centered on the click, clipped to the visible angles of the window,
// with no panning or scaling. Coordinates are device pixels.

import (
	"image"
	"math"

	"github.com/mengzhuo/germ/internal/config"
)

const radialDefaultTextSize = 13.0

type radialPoint struct{ X, Y float64 }

func (p radialPoint) sub(q radialPoint) radialPoint { return radialPoint{p.X - q.X, p.Y - q.Y} }
func (p radialPoint) length() float64               { return math.Hypot(p.X, p.Y) }

type radialSector struct {
	Polygon   []radialPoint
	Content   radialPoint
	Start     float64
	End       float64
	TextWidth float64
}

type radialLayout struct {
	Center          radialPoint
	MinimumDiameter float64
	Diameter        float64
	OuterRadius     float64
	InnerRadius     float64
	CloseRadius     float64
	Padding         float64
	TextSize        float64
	IconSize        float64
	IconTop         float64
	TextBaseline    float64
	CloseIconSize   float64
	FullCircle      bool
	Sectors         []radialSector
}

func radialPolar(center radialPoint, radius, angle float64) radialPoint {
	return radialPoint{X: center.X + radius*math.Cos(angle), Y: center.Y + radius*math.Sin(angle)}
}

func normalizeRadialTextSize(size float64) float64 {
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		return radialDefaultTextSize
	}
	return size
}

func normalizeRadialPadding(padding float64) float64 {
	if math.IsNaN(padding) || math.IsInf(padding, 0) {
		return config.RadialPaddingDefault
	}
	return min(max(padding, config.RadialPaddingMin), config.RadialPaddingMax)
}

// newRadialLayoutWithMetrics creates equal annular sectors; the first bisector points up.
func newRadialLayoutWithMetrics(origin radialPoint, count int, diameter, fontSize, padding float64) radialLayout {
	if count < 1 {
		count = 1
	}
	if count > 10 {
		count = 10
	}
	minimumDiameter := min(max(diameter, config.RadialSizeMin), config.RadialSizeMax)
	textSize := normalizeRadialTextSize(fontSize)
	minimumDiameter = math.Max(minimumDiameter, 2*textSize)
	padding = normalizeRadialPadding(padding)
	iconSize := math.Min(40, math.Ceil(1.8*textSize))
	closeIconSize := 0.85 * iconSize
	closeRadius := math.Max(textSize, closeIconSize/2)
	iconTop := 0.90 * iconSize
	textBaseline := 0.75 * iconSize
	inner := closeRadius + padding
	contentHeight := iconTop + textBaseline + textSize/4
	outer := math.Max(minimumDiameter/2, inner+2*padding+contentHeight)
	step := 2 * math.Pi / float64(count)
	layout := radialLayout{
		Center: origin, MinimumDiameter: minimumDiameter, Diameter: 2 * outer,
		OuterRadius: outer, InnerRadius: inner, CloseRadius: closeRadius, Padding: padding,
		TextSize: textSize, IconSize: iconSize, IconTop: iconTop, TextBaseline: textBaseline,
		CloseIconSize: closeIconSize, FullCircle: true, Sectors: make([]radialSector, count),
	}
	layout.fillSectors(-math.Pi/2-step/2, 3*math.Pi/2-step/2)
	return layout
}

// fillSectors distributes every action over one contiguous visible arc.
func (layout *radialLayout) fillSectors(start, end float64) {
	count := len(layout.Sectors)
	step := (end - start) / float64(count)
	contentRadius := (layout.InnerRadius + layout.OuterRadius) / 2
	textRadius := contentRadius + 0.60*layout.IconSize
	textPadding := layout.Padding
	for i := 0; i < count; i++ {
		mid := start + (float64(i)+0.5)*step
		sectorStart, sectorEnd := mid-step/2, mid+step/2
		var polygon []radialPoint
		if layout.FullCircle && count == 1 {
			mid = -math.Pi / 2
			for j := 0; j < 32; j++ {
				polygon = append(polygon, radialPolar(layout.Center, layout.OuterRadius, float64(j)*2*math.Pi/32))
			}
			sectorStart, sectorEnd = -math.Pi, math.Pi
		} else {
			gap := math.Min(2*math.Pi/180, step/8)
			sectorStart += gap / 2
			sectorEnd -= gap / 2
			segments := max(2, int(math.Ceil((sectorEnd-sectorStart)/(math.Pi/12))))
			for j := 0; j <= segments; j++ {
				angle := sectorStart + (sectorEnd-sectorStart)*float64(j)/float64(segments)
				polygon = append(polygon, radialPolar(layout.Center, layout.OuterRadius, angle))
			}
			polygon = append(polygon,
				radialPolar(layout.Center, layout.InnerRadius, sectorEnd),
				radialPolar(layout.Center, layout.InnerRadius, sectorStart),
			)
		}
		textWidth := math.Max(0, 2*textRadius*math.Sin((sectorEnd-sectorStart)/2)-2*textPadding)
		if layout.FullCircle && count == 1 {
			textWidth = layout.OuterRadius
		}
		layout.Sectors[i] = radialSector{
			Polygon: polygon, Content: radialPolar(layout.Center, contentRadius, mid),
			Start: sectorStart, End: sectorEnd, TextWidth: textWidth,
		}
	}
}

// radialVisibleArc intersects the outer circle with the window's half-planes.
func radialVisibleArc(layout radialLayout, windowWidth, windowHeight float64) (float64, float64, bool) {
	if windowWidth <= 0 || windowHeight <= 0 {
		return 0, 0, false
	}
	center, radius := layout.Center, layout.OuterRadius
	base := math.Atan2(windowHeight/2-center.Y, windowWidth/2-center.X)
	probe := radialPolar(center, radius, base)
	if probe.X < 0 || probe.Y < 0 || probe.X > windowWidth || probe.Y > windowHeight {
		return 0, 0, false
	}
	start, end := math.Inf(-1), math.Inf(1)
	constraints := []struct {
		direction float64
		distance  float64
	}{
		{direction: 0, distance: center.X},
		{direction: math.Pi, distance: windowWidth - center.X},
		{direction: math.Pi / 2, distance: center.Y},
		{direction: -math.Pi / 2, distance: windowHeight - center.Y},
	}
	for _, constraint := range constraints {
		if constraint.distance >= radius {
			continue
		}
		if constraint.distance <= -radius {
			return 0, 0, false
		}
		half := math.Acos(min(1, max(-1, -constraint.distance/radius)))
		middle := base + math.Remainder(constraint.direction-base, 2*math.Pi)
		start = max(start, middle-half)
		end = min(end, middle+half)
	}
	if end-start <= 0.000001 {
		return 0, 0, false
	}
	return start, end, true
}

// newRadialLayoutInWindow keeps the click fixed and removes only hidden angles.
func newRadialLayoutInWindowWithMetrics(origin radialPoint, count int, diameter, fontSize, padding, windowWidth, windowHeight float64) radialLayout {
	layout := newRadialLayoutWithMetrics(origin, count, diameter, fontSize, padding)
	start, end, ok := radialVisibleArc(layout, windowWidth, windowHeight)
	if !ok || end-start >= 2*math.Pi-0.000001 {
		return layout
	}
	layout.FullCircle = false
	layout.fillSectors(start, end)
	return layout
}

// radialTextFits checks the measured label box at the same baseline and
// center the renderer uses. The chord in radialSector.TextWidth is measured
// at textRadius, but the label is anchored at Content; near a clipped window
// edge the wedge can be narrower there, so the box must stay in the polygon.
// Padding is the same horizontal margin the text-width estimate reserves.
func radialTextFits(sector radialSector, layout radialLayout, sz image.Point) bool {
	if sz.X <= 0 || sz.Y <= 0 {
		return false
	}
	x := math.Round(sector.Content.X - float64(sz.X)/2)
	y := math.Round(sector.Content.Y + layout.TextBaseline - float64(sz.Y)*0.80)
	x0, x1 := x-layout.Padding, x+float64(sz.X)+layout.Padding
	y0, y1 := y, y+float64(sz.Y)
	midX, midY := (x0+x1)/2, (y0+y1)/2
	for _, pt := range []radialPoint{
		{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1},
		{midX, y0}, {midX, y1}, {x0, midY}, {x1, midY}, {midX, midY},
	} {
		if !radialPointInPolygon(pt, sector.Polygon) {
			return false
		}
	}
	return true
}

// fitRadialText shows a complete label or hides it when the sector is too narrow.
func fitRadialText(text string, width float64, measure func(string) float64) string {
	if measure(text) <= width {
		return text
	}
	return ""
}

func radialPointInPolygon(point radialPoint, polygon []radialPoint) bool {
	inside := false
	for i, j := 0, len(polygon)-1; i < len(polygon); j, i = i, i+1 {
		a, b := polygon[i], polygon[j]
		if (a.Y > point.Y) != (b.Y > point.Y) && point.X < (b.X-a.X)*(point.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
	}
	return inside
}

type radialHit struct {
	Action  int
	Close   bool
	Outside bool
}

// radialOrder moves the active item to the top of the paint/hit order without
// changing which sector belongs to which action.
func radialOrder(count, active int) []int {
	order := make([]int, count)
	for i := range order {
		order[i] = i
	}
	if active >= 0 && active < count {
		order = append(append(order[:active], order[active+1:]...), active)
	}
	return order
}

// hitRadial checks the displayed center first, then current polygons topmost first.
func hitRadial(layout radialLayout, order []int, point radialPoint) radialHit {
	if point.sub(layout.Center).length() <= layout.CloseRadius {
		return radialHit{Action: -1, Close: true}
	}
	if len(order) != len(layout.Sectors) {
		order = make([]int, len(layout.Sectors))
		for i := range order {
			order[i] = i
		}
	}
	for n := len(order) - 1; n >= 0; n-- {
		i := order[n]
		if radialPointInPolygon(point, layout.Sectors[i].Polygon) {
			return radialHit{Action: i}
		}
	}
	return radialHit{Action: -1, Outside: true}
}

func radialBounds(layout radialLayout) image.Rectangle {
	r := layout.OuterRadius
	return image.Rect(int(math.Floor(layout.Center.X-r)), int(math.Floor(layout.Center.Y-r)), int(math.Ceil(layout.Center.X+r)), int(math.Ceil(layout.Center.Y+r)))
}
