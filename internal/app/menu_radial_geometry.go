package app

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/mengzhuo/germ/internal/config"
)

const radialDefaultTextSize = 13.0

type radialPoint struct{ X, Y float64 }

func (p radialPoint) add(q radialPoint) radialPoint { return radialPoint{p.X + q.X, p.Y + q.Y} }
func (p radialPoint) sub(q radialPoint) radialPoint { return radialPoint{p.X - q.X, p.Y - q.Y} }
func (p radialPoint) mul(v float64) radialPoint     { return radialPoint{p.X * v, p.Y * v} }
func (p radialPoint) length() float64               { return math.Hypot(p.X, p.Y) }

func radialFromCore(p core.Point) radialPoint { return radialPoint{X: float64(p.X), Y: float64(p.Y)} }
func radialToCore(p radialPoint) core.Point {
	return core.Point{X: core.Points(p.X), Y: core.Points(p.Y)}
}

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

// newRadialLayout uses Germ's default font size and padding for geometry-only callers.
func newRadialLayout(origin core.Point, count int, diameter float64) radialLayout {
	return newRadialLayoutWithMetrics(origin, count, diameter, radialDefaultTextSize, config.RadialPaddingDefault)
}

// newRadialLayoutWithFontSize uses the default padding for compatibility with geometry callers.
func newRadialLayoutWithFontSize(origin core.Point, count int, diameter, fontSize float64) radialLayout {
	return newRadialLayoutWithMetrics(origin, count, diameter, fontSize, config.RadialPaddingDefault)
}

// newRadialLayoutWithMetrics creates equal annular sectors; the first bisector points up.
func newRadialLayoutWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64) radialLayout {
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
		Center: radialFromCore(origin), MinimumDiameter: minimumDiameter, Diameter: 2 * outer,
		OuterRadius: outer, InnerRadius: inner, CloseRadius: closeRadius,
		Padding: padding, TextSize: textSize, IconSize: iconSize,
		IconTop: iconTop, TextBaseline: textBaseline, CloseIconSize: closeIconSize,
		FullCircle: true, Sectors: make([]radialSector, count),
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
			// A straight inner chord keeps the collision polygon convex.
			polygon = append(polygon,
				radialPolar(layout.Center, layout.InnerRadius, sectorEnd),
				radialPolar(layout.Center, layout.InnerRadius, sectorStart))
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
// The base ray points into the window, keeping the result one continuous arc.
func radialVisibleArc(layout radialLayout, window core.Size) (float64, float64, bool) {
	if window.Width <= 0 || window.Height <= 0 {
		return 0, 0, false
	}
	center, radius := layout.Center, layout.OuterRadius
	base := math.Atan2(float64(window.Height)/2-center.Y, float64(window.Width)/2-center.X)
	probe := radialPolar(center, radius, base)
	if probe.X < 0 || probe.Y < 0 || probe.X > float64(window.Width) || probe.Y > float64(window.Height) {
		// A tiny window can contain no outer-circle point on its inward ray.
		// Keep the full keyboard-accessible disk rather than inventing an arc.
		return 0, 0, false
	}
	start, end := math.Inf(-1), math.Inf(1)
	constraints := []struct {
		direction float64
		distance  float64
	}{
		{direction: 0, distance: center.X},
		{direction: math.Pi, distance: float64(window.Width) - center.X},
		{direction: math.Pi / 2, distance: center.Y},
		{direction: -math.Pi / 2, distance: float64(window.Height) - center.Y},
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

// newRadialLayoutInWindow uses Germ's default font size and padding for geometry-only callers.
func newRadialLayoutInWindow(origin core.Point, count int, diameter float64, window core.Size) radialLayout {
	return newRadialLayoutInWindowWithMetrics(origin, count, diameter, radialDefaultTextSize, config.RadialPaddingDefault, window)
}

// newRadialLayoutInWindowWithFontSize uses the default padding for compatibility with geometry callers.
func newRadialLayoutInWindowWithFontSize(origin core.Point, count int, diameter, fontSize float64, window core.Size) radialLayout {
	return newRadialLayoutInWindowWithMetrics(origin, count, diameter, fontSize, config.RadialPaddingDefault, window)
}

// newRadialLayoutInWindowWithMetrics keeps the click fixed and removes only hidden angles.
func newRadialLayoutInWindowWithMetrics(origin core.Point, count int, diameter, fontSize, padding float64, window core.Size) radialLayout {
	layout := newRadialLayoutWithMetrics(origin, count, diameter, fontSize, padding)
	start, end, ok := radialVisibleArc(layout, window)
	if !ok || end-start >= 2*math.Pi-0.000001 {
		return layout
	}
	layout.FullCircle = false
	layout.fillSectors(start, end)
	return layout
}

// fitRadialText shows a complete label or hides it when the sector is too narrow.
func fitRadialText(text string, width float64, measure func(string) float64) string {
	if measure(text) <= width {
		return text
	}
	return ""
}

func translatedRadialPolygon(polygon []radialPoint, offset radialPoint) []radialPoint {
	out := make([]radialPoint, len(polygon))
	for i, p := range polygon {
		out[i] = p.add(offset)
	}
	return out
}

func radialPolygonCentroid(polygon []radialPoint) radialPoint {
	var out radialPoint
	for _, p := range polygon {
		out = out.add(p)
	}
	if len(polygon) > 0 {
		out = out.mul(1 / float64(len(polygon)))
	}
	return out
}

func radialPolygonBounds(polygon []radialPoint) core.Bounds {
	if len(polygon) == 0 {
		return core.Bounds{}
	}
	minX, minY, maxX, maxY := polygon[0].X, polygon[0].Y, polygon[0].X, polygon[0].Y
	for _, p := range polygon[1:] {
		minX, minY = math.Min(minX, p.X), math.Min(minY, p.Y)
		maxX, maxY = math.Max(maxX, p.X), math.Max(maxY, p.Y)
	}
	return core.Bounds{
		Origin: radialToCore(radialPoint{X: minX, Y: minY}),
		Size:   core.Size{Width: core.Points(maxX - minX), Height: core.Points(maxY - minY)},
	}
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

// radialDisplayCenter applies optional drawing offsets; window layouts keep them zero.
func radialDisplayCenter(layout radialLayout, offsets []radialPoint) radialPoint {
	if len(offsets) == 0 {
		return layout.Center
	}
	return layout.Center.add(offsets[0])
}

// hitRadial checks the displayed center first, then current polygons topmost first.
func hitRadial(layout radialLayout, offsets []radialPoint, order []int, point radialPoint) radialHit {
	if point.sub(radialDisplayCenter(layout, offsets)).length() <= layout.CloseRadius {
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
		if radialPointInPolygon(point, translatedRadialPolygon(layout.Sectors[i].Polygon, offsets[i])) {
			return radialHit{Action: i}
		}
	}
	return radialHit{Action: -1, Outside: true}
}

func radialRect(x, y, width, height float64) core.Bounds {
	return core.Bounds{Origin: radialToCore(radialPoint{X: x, Y: y}), Size: core.Size{Width: core.Points(width), Height: core.Points(height)}}
}
