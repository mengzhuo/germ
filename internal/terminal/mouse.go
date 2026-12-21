package terminal

// Mouse reporting for the terminal view. The view keeps its own button state
// (the Gio pointer layer reports changed buttons), and this API encodes the
// reports with the terminal's live mouse modes.

import (
	"bytes"

	"github.com/mengzhuo/germ/internal/terminal/internal/vt"
)

// MouseAction is the phase of a reported mouse event.
type MouseAction uint8

const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMotion
)

// MouseButton is a terminal mouse button or wheel direction. The values
// mirror the internal vt encoding values.
type MouseButton uint8

const (
	MouseButtonNone MouseButton = iota
	MouseButtonLeft
	MouseButtonRight
	MouseButtonMiddle
	MouseWheelUp
	MouseWheelDown
	MouseWheelLeft
	MouseWheelRight
	MouseButtonBack
	MouseButtonForward
)

// MouseMods are the modifier keys sent with a mouse report.
type MouseMods struct {
	Shift, Ctrl, Alt, Super bool
}

func mouseVTMods(m MouseMods) vt.Mods {
	var out vt.Mods
	if m.Shift {
		out |= vt.ModShift
	}
	if m.Ctrl {
		out |= vt.ModCtrl
	}
	if m.Alt {
		out |= vt.ModAlt
	}
	if m.Super {
		out |= vt.ModSuper
	}
	return out
}

// SendMouse encodes one mouse report for the program using the terminal's
// current mouse tracking mode and protocol. col and row are the 0-based cell
// under the pointer; x and y are the same pointer position in local grid
// pixels (used by the SGR-pixels protocol). cols, rows, cellW and cellH
// describe that grid. pressed is whether any mouse button is currently
// reported as held: it decides whether motion is reported in button-drag
// mode. It reports false when the event is not reportable or the program's
// input queue is full.
func (t *Terminal) SendMouse(action MouseAction, button MouseButton, mods MouseMods, col, row int, x, y float32, cols, rows, cellW, cellH int, pressed bool) bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	if t.term == nil {
		t.mu.Unlock()
		return false
	}
	if t.mouse == nil {
		var err error
		if t.mouse, err = vt.NewMouseEncoder(); err != nil {
			t.mu.Unlock()
			return false
		}
	}
	cw, ch := max(cellW, 1), max(cellH, 1)
	width, height := max(cols, 1)*cw, max(rows, 1)*ch
	if !t.term.Mode(vt.Mode(1016)) {
		// Cell protocols send a cell centre. The caller derived col/row from
		// its fractional cell advance; mixing those with the integer cellW
		// here would drift onto the next cell at some window widths.
		x = (float32(col) + .5) * float32(cw)
		y = (float32(row) + .5) * float32(ch)
	}
	t.mouse.Sync(t.term, width, height, cw, ch, 0, 0, pressed)
	data := t.mouse.Encode(vt.MouseAction(action), int(button), mouseVTMods(mods), x, y)
	if len(data) == 0 {
		t.mu.Unlock()
		return false
	}
	var accepted bool
	if action == MouseMotion {
		accepted = t.in.pushMotion(bytes.Clone(data))
	} else {
		accepted = t.in.pushKind(bytes.Clone(data), inputNormal) == pushAccepted
	}
	t.mu.Unlock()
	if !accepted {
		t.notifyInputDropped()
	}
	return accepted
}
