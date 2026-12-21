package vt

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mengzhuo/govt"
	govtrender "github.com/mengzhuo/govt/render"
)

// RenderState is an immutable viewport snapshot with incremental dirty rows.
type RenderState struct {
	frame    govtrender.Frame
	tracker  govtrender.BufferedTracker
	term     *Terminal
	row      int
	cells    []Cell
	raw      []govt.Cell
	styleIDs map[govt.Style]uint16
	clean    bool
}

func NewRenderState() (*RenderState, error) { return &RenderState{row: -1}, nil }

func (r *RenderState) Free() { *r = RenderState{row: -1} }

func (r *RenderState) BeginUpdate(t *Terminal) error {
	if t == nil || t.core == nil {
		r.frame = govtrender.Frame{}
		r.term = nil
		r.row = -1
		return nil
	}
	r.frame = r.tracker.Capture(t.core)
	r.term = t
	r.row = -1
	r.cells = nil
	r.raw = nil
	r.clean = false
	return nil
}

func (r *RenderState) EndUpdate() {}

func (r *RenderState) Update(t *Terminal) error {
	if err := r.BeginUpdate(t); err != nil {
		return err
	}
	r.EndUpdate()
	return nil
}

// Clean marks every row in the current frame as drawn.
func (r *RenderState) Clean() {
	for i := range r.frame.Dirty {
		r.frame.Dirty[i] = false
	}
	r.clean = true
}

// Dirty is how much of a frame changed.
type Dirty int32

const (
	Clean Dirty = iota
	Partial
	Full
)

func (r *RenderState) Dirty() Dirty {
	if r.clean {
		return Clean
	}
	if len(r.frame.Dirty) == 0 {
		return Clean
	}
	all := true
	for _, dirty := range r.frame.Dirty {
		if dirty {
			if !all {
				return Partial
			}
		} else {
			all = false
		}
	}
	if all {
		return Full
	}
	for _, dirty := range r.frame.Dirty {
		if dirty {
			return Partial
		}
	}
	return Clean
}

func (r *RenderState) Size() (cols, rows int) { return r.frame.Cols, r.frame.Height }

// Colors are the resolved colors of a frame.
type Colors struct {
	Background, Foreground RGB
	Cursor                 RGB
	HasCursor              bool
	Palette                [256]RGB
}

func resolvedRGB(c govt.Color, palette *govt.Palette) RGB {
	if c.IsPalette() && palette != nil {
		c = palette[c.PaletteIndex()]
	}
	r, g, b := c.RGB()
	return RGB{r, g, b}
}

func (r *RenderState) Colors() Colors {
	out := Colors{
		Foreground: resolvedRGB(r.frame.DefaultFG, r.frame.Palette),
		Background: resolvedRGB(r.frame.DefaultBG, r.frame.Palette),
	}
	out.Cursor, out.HasCursor = rgbOf(r.frame.CursorColor)
	if out.HasCursor {
		out.Cursor = resolvedRGB(r.frame.CursorColor, r.frame.Palette)
	}
	for i, c := range r.frame.Palette {
		out.Palette[i] = resolvedRGB(c, r.frame.Palette)
	}
	return out
}

// Cursor is the cursor of a frame.
type Cursor struct {
	InView            bool
	X, Y              int
	WideTail          bool
	Visible, Blinking bool
	Password          bool
	Style             CursorStyle
}

func (r *RenderState) Cursor() Cursor {
	c := r.frame.Cursor
	y := c.Y - r.frame.Viewport.Offset
	out := Cursor{InView: y >= 0 && y < r.frame.Height, X: c.X, Y: y, Visible: c.Visible, Blinking: c.Blink}
	if out.InView && c.X >= 0 && c.X < r.frame.Cols && y >= 0 && y < len(r.frame.Rows) {
		out.WideTail = r.frame.Rows[y].Cells[c.X].Cont
	}
	switch c.Style {
	case govt.CursorBar:
		out.Style = CursorBar
	case govt.CursorUnderline, govt.CursorDoubleUnderline:
		out.Style = CursorUnderline
	case govt.CursorBlockHollow:
		out.Style = CursorBlockHollow
	default:
		out.Style = CursorBlock
	}
	return out
}

func (r *RenderState) Rows() { r.row = -1 }

func (r *RenderState) NextRow() bool {
	if r.row+1 >= len(r.frame.Rows) {
		r.row = len(r.frame.Rows)
		return false
	}
	r.row++
	r.cells = nil
	r.raw = nil
	return true
}

func (r *RenderState) RowDirty() bool {
	return r.row >= 0 && r.row < len(r.frame.Dirty) && r.frame.Dirty[r.row]
}

func (r *RenderState) RowWrapped() bool {
	return r.row >= 0 && r.row < len(r.frame.Rows) && r.frame.Rows[r.row].Wrapped
}

func (r *RenderState) RowPrompt() RowPrompt {
	if r.term == nil || r.term.core == nil || r.row < 0 {
		return NoPrompt
	}
	prompt, _ := r.term.Row(r.row)
	return prompt
}

func (r *RenderState) RowID() RowID {
	if r.row < 0 || r.row >= len(r.frame.Rows) {
		return RowID{}
	}
	return RowID{bits: [2]uint64{r.frame.Rows[r.row].ID, r.frame.Rows[r.row].ID}}
}

func (r *RenderState) RowSelection() (start, end int, ok bool) {
	if r.term == nil || r.term.core == nil || r.term.selection == nil || r.row < 0 || r.row >= len(r.frame.Rows) {
		return 0, 0, false
	}
	historyRow := r.term.core.TopHistoryRow() + r.row
	if r.term.rectSelect != nil {
		s := *r.term.rectSelect
		top, bottom := s.start.row, s.end.row
		left, right := s.start.col, s.end.col
		if top > bottom {
			top, bottom = bottom, top
		}
		if left > right {
			left, right = right, left
		}
		if historyRow < top || historyRow > bottom {
			return 0, 0, false
		}
		return left, right, true
	}
	selection, found := r.term.selection.Resolve(r.term.core)
	if !found || historyRow < selection.Start.Row || historyRow > selection.End.Row {
		return 0, 0, false
	}
	start, end = 0, r.frame.Cols-1
	if historyRow == selection.Start.Row {
		start = selection.Start.Col
	}
	if historyRow == selection.End.Row {
		end = selection.End.Col
	}
	return start, end, start <= end
}

// Wide is how wide a cell's character is.
type Wide uint8

const (
	Narrow Wide = iota
	WideChar
	SpacerTail
	SpacerHead
)

// Cell is a cell of a row.
type Cell struct {
	Codepoint     rune
	Grapheme      bool
	Style         uint16
	Wide          Wide
	Hyperlink     bool
	Background    RGB
	HasBackground bool
	Palette       bool
}

func (r *RenderState) RowCells() []Cell {
	if r.row < 0 || r.row >= len(r.frame.Rows) {
		return nil
	}
	r.raw = r.frame.Rows[r.row].Cells
	r.cells = make([]Cell, len(r.raw))
	if r.styleIDs == nil {
		r.styleIDs = make(map[govt.Style]uint16)
	}
	for i, c := range r.raw {
		out := Cell{Codepoint: c.Rune, Grapheme: c.CombiningLen() > 0, Hyperlink: c.Link != 0}
		if c.Wide {
			out.Wide = WideChar
		} else if c.Cont {
			out.Wide = SpacerTail
		}
		if c.Style != (govt.Style{}) {
			id := r.styleIDs[c.Style]
			if id == 0 {
				id = uint16(len(r.styleIDs) + 1)
				r.styleIDs[c.Style] = id
			}
			out.Style = id
		}
		if !c.Style.BG.IsDefault() {
			out.HasBackground = true
			out.Palette = c.Style.BG.IsPalette()
			if out.Palette {
				out.Background.R = c.Style.BG.PaletteIndex()
			} else {
				out.Background = resolvedRGB(c.Style.BG, r.frame.Palette)
			}
		}
		r.cells[i] = out
	}
	return r.cells
}

// Color is the color of a style: none, palette index or RGB.
type Color struct {
	Kind  uint8
	Index uint8
	RGB   RGB
}

func styleColor(c govt.Color) Color {
	switch {
	case c.IsPalette():
		return Color{Kind: 1, Index: c.PaletteIndex()}
	case c.IsRGB():
		r, g, b := c.RGB()
		return Color{Kind: 2, RGB: RGB{r, g, b}}
	default:
		return Color{}
	}
}

const (
	UnderlineNone = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// Style is how a cell's text shows.
type Style struct {
	FG, BG, UnderlineColor                                                  Color
	Bold, Italic, Faint, Blink, Inverse, Invisible, Strikethrough, Overline bool
	Underline                                                               int
}

// SGR returns the SGR sequence that sets the style from none.
func (s Style) SGR() string {
	p := []string{"0"}
	add := func(on bool, code string) {
		if on {
			p = append(p, code)
		}
	}
	add(s.Bold, "1")
	add(s.Faint, "2")
	add(s.Italic, "3")
	switch s.Underline {
	case UnderlineNone:
	case UnderlineSingle:
		p = append(p, "4")
	default:
		p = append(p, "4:"+strconv.Itoa(s.Underline))
	}
	add(s.Blink, "5")
	add(s.Inverse, "7")
	add(s.Invisible, "8")
	add(s.Strikethrough, "9")
	add(s.Overline, "53")
	for _, c := range []struct {
		c    Color
		base string
	}{{s.FG, "38"}, {s.BG, "48"}, {s.UnderlineColor, "58"}} {
		switch c.c.Kind {
		case 1:
			p = append(p, c.base+":5:"+strconv.Itoa(int(c.c.Index)))
		case 2:
			p = append(p, fmt.Sprintf("%s:2::%d:%d:%d", c.base, c.c.RGB.R, c.c.RGB.G, c.c.RGB.B))
		}
	}
	return "\x1b[" + strings.Join(p, ";") + "m"
}

func styleOf(s govt.Style) Style {
	return Style{
		FG: styleColor(s.FG), BG: styleColor(s.BG), UnderlineColor: styleColor(s.UnderlineColor),
		Bold: s.Has(govt.AttrBold), Italic: s.Has(govt.AttrItalic), Faint: s.Has(govt.AttrFaint),
		Blink: s.Has(govt.AttrBlink) || s.Has(govt.AttrRapidBlink), Inverse: s.Has(govt.AttrReverse),
		Invisible: s.Has(govt.AttrConceal), Strikethrough: s.Has(govt.AttrStrike),
		Overline: s.Has(govt.AttrOverline), Underline: int(s.Underline()),
	}
}

func (r *RenderState) CellStyle(x int) Style {
	if x < 0 || x >= len(r.raw) {
		return Style{}
	}
	return styleOf(r.raw[x].Style)
}

func (r *RenderState) CellGraphemes(x int, buf []rune) []rune {
	if x < 0 || x >= len(r.raw) {
		return buf
	}
	c := r.raw[x]
	if c.Rune != 0 {
		buf = append(buf, c.Rune)
	}
	for i := 0; i < c.CombiningLen(); i++ {
		buf = append(buf, c.CombiningAt(i))
	}
	return buf
}
