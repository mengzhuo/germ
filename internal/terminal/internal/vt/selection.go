package vt

import (
	"math"

	govtselection "github.com/mengzhuo/govt/selection"
)

// Gesture turns pointer presses and drags into cell, word or line selections.
type Gesture struct {
	interval     uint64
	distance     float64
	lastTime     uint64
	lastX, lastY float64
	clicks       int
	anchor       GridRef
	anchorID     uint64
	anchorOffset int
	current      GridRef
	kind         govtselection.Kind
	active       bool
	dragged      bool
	autoscroll   int
}

// Geometry is the grid in pixels, for drags.
type Geometry struct {
	Columns, CellWidth, PadLeft, Height int
}

func NewGesture(interval uint64, distance float64) (*Gesture, error) {
	return &Gesture{interval: interval, distance: distance}, nil
}

func (g *Gesture) Free(t *Terminal) { *g = Gesture{} }

func (g *Gesture) makeSelection(t *Terminal, current GridRef) (Selection, bool) {
	if t == nil || t.core == nil {
		return Selection{}, false
	}
	// Output and reflow move physical rows. Re-resolve the anchor by its
	// logical line ID instead of trusting the row captured at Press time.
	if g.anchorID != 0 {
		if row, ok := t.rowForIdentity(g.anchorID, g.anchorOffset); ok {
			g.anchor.row = row
		}
	}
	var sel *govtselection.Selection
	switch g.kind {
	case govtselection.Word:
		sel = govtselection.SelectWord(t.core, selectionPoint(current))
	case govtselection.Line:
		sel = govtselection.SelectLine(t.core, selectionPoint(current))
	default:
		sel = govtselection.NewAt(t.core, selectionPoint(g.anchor))
		sel.ExtendAt(t.core, selectionPoint(current))
	}
	if g.kind != govtselection.Cell && g.active {
		base := govtselection.NewAt(t.core, selectionPoint(g.anchor))
		base.ExtendAt(t.core, selectionPoint(current))
		sel = base
		if g.kind == govtselection.Word {
			a := govtselection.SelectWord(t.core, selectionPoint(g.anchor))
			b := govtselection.SelectWord(t.core, selectionPoint(current))
			ar, aok := a.Resolve(t.core)
			br, bok := b.Resolve(t.core)
			if aok && bok {
				start, end := ar.Start, br.End
				if ar.Start.Row > br.Start.Row || (ar.Start.Row == br.Start.Row && ar.Start.Col > br.Start.Col) {
					start, end = br.Start, ar.End
				}
				base = govtselection.NewAt(t.core, start)
				base.ExtendAt(t.core, end)
				sel = base
			}
		} else if g.kind == govtselection.Line {
			start := g.anchor
			end := current
			if current.row < g.anchor.row {
				start, end = end, start
			}
			start.col = 0
			cols, _ := t.core.Size()
			end.col = cols - 1
			sel = govtselection.NewAt(t.core, selectionPoint(start))
			sel.ExtendAt(t.core, selectionPoint(end))
		}
	}
	r, ok := sel.Resolve(t.core)
	if !ok {
		return Selection{}, false
	}
	return Selection{start: t.ref(r.Start), end: t.ref(r.End)}, true
}

func (g *Gesture) Press(t *Terminal, ref GridRef, x, y float64, ns uint64) (Selection, bool) {
	near := math.Hypot(x-g.lastX, y-g.lastY) <= g.distance
	if g.lastTime != 0 && ns >= g.lastTime && ns-g.lastTime <= g.interval && near && ref.row == g.current.row && ref.col == g.current.col {
		g.clicks = min(g.clicks+1, 3)
	} else {
		g.clicks = 1
	}
	g.lastTime, g.lastX, g.lastY = ns, x, y
	g.anchor, g.current = ref, ref
	g.anchorID, g.anchorOffset = t.rowIdentity(ref.row)
	g.active, g.dragged, g.autoscroll = true, false, 0
	switch g.clicks {
	case 2:
		g.kind = govtselection.Word
	case 3:
		g.kind = govtselection.Line
	default:
		g.kind = govtselection.Cell
		// A plain click clears an existing selection. A cell selection starts
		// only when the pointer drags; CopyOnSelect must not copy one character.
		return Selection{}, false
	}
	return g.makeSelection(t, ref)
}

func (g *Gesture) Drag(t *Terminal, ref GridRef, x, y float64, geo Geometry, rect bool) (Selection, bool) {
	if !g.active {
		return Selection{}, false
	}
	g.dragged = g.dragged || ref.row != g.anchor.row || ref.col != g.anchor.col
	g.current = ref
	_, rows := t.Size()
	g.autoscroll = 0
	if y < 0 {
		g.autoscroll = -1
	} else if geo.Height > 0 && y >= float64(geo.Height) {
		g.autoscroll = 1
	} else if ref.row <= t.core.TopHistoryRow() && y <= 0 {
		g.autoscroll = -1
	} else if ref.row >= t.core.TopHistoryRow()+rows-1 && y >= float64(geo.Height) {
		g.autoscroll = 1
	}
	return g.makeSelection(t, ref)
}

func (g *Gesture) Tick(t *Terminal, col, row int, x, y float64, geo Geometry, rect bool) (Selection, bool) {
	ref, ok := t.CellAt(col, row)
	if !ok {
		return Selection{}, false
	}
	return g.Drag(t, ref, x, y, geo, rect)
}

func (g *Gesture) Release(t *Terminal, ref *GridRef) {
	g.active = false
	g.autoscroll = 0
	if ref != nil {
		g.current = *ref
	}
}

func (g *Gesture) Dragged(t *Terminal) bool   { return g.dragged }
func (g *Gesture) Autoscroll(t *Terminal) int { return g.autoscroll }
func (g *Gesture) Reset(t *Terminal) {
	interval, distance := g.interval, g.distance
	*g = Gesture{interval: interval, distance: distance}
}
