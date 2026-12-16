package terminal

import (
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal/internal/vt"
	"github.com/nsgo-dev/nsgo/core"
)

// cursorBlink runs on the platform's animation graph. Only the cursor's
// alpha is bound: the screen stays cached and the engine does no frame work.
// Its phase depends on the blink state alone, never on the cursor's place:
// a TUI moves the cursor as it redraws, and restarting the blink on every
// move kept it lit and flickering between the places it is drawn.
func (v *view) cursorBlink() {
	v.cursorAlpha = core.NewAnimatedValue(v.cx, 1)
	v.cursor = core.NewSignal(v.cx, vt.Cursor{})
	v.blinkOn = core.NewSignal(v.cx, false)
	v.cx.Effect(func() {
		cur := v.cursor.Get()
		on := cur.Visible && cur.InView && cur.Blinking && v.focused.Get() && v.composing.Get() == "" && !v.cx.Env().ReduceMotion()
		if v.blinkOn.Get() != on {
			v.blinkOn.Set(on)
		}
	})
	var run *core.AnimationRun
	v.cx.Cleanup(func() {
		if run != nil {
			run.Stop()
		}
	})
	v.cx.Effect(func() {
		if !v.blinkOn.Get() {
			if run != nil {
				run.Stop()
				run = nil
			}
			v.cursorAlpha.Set(1)
			return
		}
		if run != nil {
			return
		}
		if v.p.SmoothBlink {
			// Fades out and back in, on every frame of the platform's animation graph.
			animation := core.ValueKeyframes(v.cursorAlpha, core.KeyframeTiming{Duration: time.Second, Iterations: core.Forever, Easing: core.BezierEasing(core.EaseInOut)}, core.StopAt(0, 1), core.StopAt(0.5, 0), core.StopAt(1, 1))
			run := v.cx.StartAnimation(animation, nil)
			v.cx.Cleanup(run.Stop)
			return
		}
		animation := core.ValueKeyframes(v.cursorAlpha, core.KeyframeTiming{Duration: time.Second, Iterations: core.Forever, Easing: core.StepsEasing(1, core.JumpEnd)}, core.StopAt(0, 1), core.StopAt(0.5, 0), core.StopAt(1, 1))
		run = v.cx.StartAnimation(core.AtFrameRate(animation, 2), nil)
	})
}

// CursorPaint is the cursor a View would draw, given to View.CursorPainter
// to draw in its place. Positions are in the view's points.
type CursorPaint struct {
	// Cell is the cursor's cell: both cells of a wide character.
	Cell core.Bounds
	// CellWidth is the width of one cell of the grid.
	CellWidth float32
	// Style is the cursor's shape; Hollow that it is drawn as an outline,
	// as programs may ask for.
	Style  CursorStyle
	Hollow bool
	// Focused reports that the view has the keyboard focus; Blinking that
	// the cursor blinks; Composing that an input method composes at it.
	Focused, Blinking, Composing bool
	// Color is the cursor's color, TextColor that of the text it covers.
	Color, TextColor core.Color
	// Text is the character under the cursor, empty for a blank cell.
	Text string

	frame *frame
	run   *cursorCell
	base  float32
}

// DrawText draws the character under the cursor in TextColor with its cell's
// top left at x, y, as the view draws it over a block cursor. It draws box
// drawing and block characters as the grid does.
func (c CursorPaint) DrawText(d *core.Drawing, x, y float32) {
	if c.frame == nil || c.run == nil || len(c.run.text) == 0 || c.run.text[0] == ' ' {
		return
	}
	f := c.frame
	if len(c.run.text) == 1 && drawGraphics(d, c.run.text[0], x, y, f.v.cellW, f.v.cellH, f.v.ratio, c.TextColor) {
		return
	}
	d.SetFillColor(c.TextColor).FillText(string(c.run.text), x, y+c.base, f.fontOf(c.run.bold, c.run.italic))
}

// Blink binds the drawing's alpha to the cursor's blink, so what d draws
// next blinks as the view's own cursor does without drawing again. It does
// nothing for a cursor that does not blink.
func (c CursorPaint) Blink(d *core.Drawing) {
	if c.frame == nil || !c.Focused || !c.Blinking || c.Composing {
		return
	}
	d.SetAlpha(1).Bind(core.ArgA, c.frame.v.cursorAlpha)
}

// paintCursor gives the cursor to the View's CursorPainter, which returns
// how soon to draw again.
func (f *frame) paintCursor(paint func(*core.Drawing, CursorPaint) time.Duration, cur vt.Cursor, run *cursorCell,
	x, y, w, base float32, color, text core.Color) time.Duration {
	style := CursorBlock
	switch cur.Style {
	case vt.CursorBar:
		style = CursorBar
	case vt.CursorUnderline:
		style = CursorUnderline
	}
	c := CursorPaint{
		Cell:      core.Bounds{Origin: core.Point{X: core.Points(x), Y: core.Points(y)}, Size: core.Size{Width: core.Points(w), Height: core.Points(f.v.cellH)}},
		CellWidth: f.v.cellW,
		Style:     style,
		Hollow:    cur.Style == vt.CursorBlockHollow,
		Focused:   f.focused,
		Blinking:  cur.Blinking,
		Composing: f.composing != "",
		Color:     color,
		TextColor: text,
		frame:     f,
		run:       run,
		base:      base,
	}
	if len(run.text) > 0 && run.text[0] != ' ' {
		c.Text = string(run.text)
	}
	f.d.Save()
	next := paint(f.d, c)
	f.d.Restore()
	return next
}
