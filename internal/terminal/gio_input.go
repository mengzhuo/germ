package terminal

// Gio-facing selection and scroll helpers. They reuse the same vt.Gesture and
// RenderState a terminal view uses, so the selection model stays identical.

import (
	"time"

	"github.com/mengzhuo/germ/internal/terminal/internal/vt"
)

// SelectionGesture holds the double-click/drag state for a Gio terminal view.
type SelectionGesture struct {
	g         *vt.Gesture
	extending bool
}

func NewSelectionGesture() (*SelectionGesture, error) {
	g, err := vt.NewGesture(uint64(500*time.Millisecond), 5)
	if err != nil {
		return nil, err
	}
	return &SelectionGesture{g: g}, nil
}

// Press starts a selection at col,row, or extends an existing one with shift.
func (s *SelectionGesture) Press(t *Terminal, col, row int, x, y float64, shift bool) {
	if t == nil || s == nil || s.g == nil {
		return
	}
	t.mu.Lock()
	if t.term == nil {
		t.mu.Unlock()
		return
	}
	ref, ok := t.term.CellAt(col, row)
	if !ok {
		t.mu.Unlock()
		return
	}
	// Shift-click extends an existing selection. With no selection to
	// extend -- the usual Shift-drag in a mouse-capturing TUI -- it has to
	// seed a new drag at this cell; ExtendSelection alone would return false
	// and the following Drag would never have a gesture Press to extend.
	if shift && t.term.ExtendSelection(ref) {
		s.extending = true
	} else {
		s.extending = false
		if sel, ok := s.g.Press(t.term, ref, x, y, uint64(time.Now().UnixNano())); ok {
			t.term.SetSelection(&sel)
		} else {
			t.term.SetSelection(nil)
		}
	}
	t.mu.Unlock()
	t.redraw()
}

func (s *SelectionGesture) Drag(t *Terminal, col, row int, x, y float64, cols, rows, cellW, cellH int) {
	if t == nil || s == nil || s.g == nil {
		return
	}
	t.mu.Lock()
	if t.term == nil {
		t.mu.Unlock()
		return
	}
	ref, ok := t.term.CellAt(col, row)
	if !ok {
		t.mu.Unlock()
		return
	}
	if s.extending {
		t.term.ExtendSelection(ref)
	} else {
		geo := vt.Geometry{Columns: cols, CellWidth: cellW, Height: rows * cellH}
		if sel, ok := s.g.Drag(t.term, ref, x, y, geo, false); ok {
			t.term.SetSelection(&sel)
		}
	}
	t.mu.Unlock()
	t.redraw()
}

func (s *SelectionGesture) Release(t *Terminal, col, row int, valid bool) {
	if t == nil || s == nil || s.g == nil {
		return
	}
	t.mu.Lock()
	if t.term == nil {
		t.mu.Unlock()
		return
	}
	if s.extending {
		s.extending = false
	} else if valid {
		if ref, ok := t.term.CellAt(col, row); ok {
			s.g.Release(t.term, &ref)
		} else {
			s.g.Release(t.term, nil)
		}
	} else {
		s.g.Release(t.term, nil)
	}
	t.mu.Unlock()
	t.redraw()
}

// SelectedText returns the selected terminal text.
func (t *Terminal) SelectedText() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.term == nil {
		return ""
	}
	s, _ := t.term.SelectionText()
	return s
}

// SelectAllText selects the whole scrollback plus the screen.
func (t *Terminal) SelectAllText() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	if t.term == nil {
		t.mu.Unlock()
		return false
	}
	s, ok := t.term.SelectAll()
	if ok {
		t.term.SetSelection(&s)
	}
	t.mu.Unlock()
	t.redraw()
	return ok
}

func (t *Terminal) ClearSelection() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.term != nil {
		t.term.SetSelection(nil)
	}
	t.mu.Unlock()
	t.redraw()
}

// ScrollByLines scrolls the viewport; positive values move toward older output.
func (t *Terminal) ScrollByLines(rows int) {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.term != nil {
		// Terminal.ScrollByLines uses positive for older output; vt.ScrollBy
		// uses the opposite sign (negative for older).
		t.term.ScrollBy(-rows)
	}
	t.mu.Unlock()
	t.redraw()
}

func (t *Terminal) ScrollToBottom() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.term != nil {
		t.term.ScrollToBottom()
	}
	t.mu.Unlock()
	t.redraw()
}

func (t *Terminal) ScrollToTop() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.term != nil {
		t.term.ScrollToTop()
	}
	t.mu.Unlock()
	t.redraw()
}

// ApplyTheme installs the configured terminal theme (same path as the View).
func (t *Terminal) ApplyTheme(th *Theme) {
	if t == nil || th == nil {
		return
	}
	t.mu.Lock()
	if t.term != nil {
		t.useTheme(th)
	}
	t.mu.Unlock()
	t.redraw()
}

// ScrollInfo is the scrollback viewport as seen by the Gio renderer.
// Offset is the first visible history row, Len the viewport height and
// Total the history length in rows.
type ScrollInfo struct {
	Total, Offset, Len int
}

// ScrollInfo returns the current viewport's scroll position. A zero
// value means there is no screen yet.
func (t *Terminal) ScrollInfo() ScrollInfo {
	if t == nil {
		return ScrollInfo{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.term == nil {
		return ScrollInfo{}
	}
	s := t.term.Scrollbar()
	return ScrollInfo{Total: int(s.Total), Offset: int(s.Offset), Len: int(s.Len)}
}
