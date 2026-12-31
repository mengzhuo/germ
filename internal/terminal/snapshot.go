package terminal

import (
	"fmt"

	"github.com/mengzhuo/germ/internal/terminal/internal/vt"
)

// ScreenColor is a resolved 8-bit RGB terminal color.
type ScreenColor struct{ R, G, B uint8 }

// ScreenCell is one cell of a terminal screen snapshot for a Gio renderer.
type ScreenCell struct {
	Text                                                                      string
	FG, BG                                                                    ScreenColor
	Bold, Italic, Underline, Strikethrough, Blink, Faint, Invisible, Overline bool
	Selected                                                                  bool
	Wide                                                                      bool // first cell of a two-column character
	Cont                                                                      bool // continuation (second) cell of a wide character
}

var screenASCIIStrings = func() (out [128]string) {
	for i := 32; i < len(out); i++ {
		out[i] = string(rune(i))
	}
	return out
}()

func screenGraphemeText(buf []rune) string {
	if len(buf) == 1 && buf[0] >= ' ' && buf[0] <= '~' {
		return screenASCIIStrings[buf[0]]
	}
	return string(buf)
}

func screenRunesEqualString(text string, buf []rune) bool {
	i := 0
	for _, r := range text {
		if i >= len(buf) || r != buf[i] {
			return false
		}
		i++
	}
	return i == len(buf)
}

// ScreenRowKey identifies a rendered row across scrolling. Gen changes when
// the row content changes.
type ScreenRowKey struct{ ID, Gen uint64 }

// ScreenSnapshot is a copy of the terminal viewport, reusable between frames.
type ScreenSnapshot struct {
	Cols, Rows                                    int
	Cells                                         []ScreenCell   // row-major, len = Cols*Rows
	RowKeys                                       []ScreenRowKey // len = Rows; stable identity of each row
	Foreground, Background, CursorColor           ScreenColor
	Palette                                       [256]ScreenColor
	CursorX, CursorY                              int
	CursorVisible, CursorBlinking, CursorPassword bool
}

func screenRGB(c vt.RGB) ScreenColor { return ScreenColor{c.R, c.G, c.B} }

func screenColor(c vt.Color, fallback ScreenColor, palette [256]vt.RGB) ScreenColor {
	switch c.Kind {
	case 1:
		if int(c.Index) < len(palette) {
			return screenRGB(palette[c.Index])
		}
	case 2:
		return screenRGB(c.RGB)
	}
	return fallback
}

// Snapshot copies the current viewport into out with no UI view attached.
// It reads the same RenderState the View would, so colors and cell text match.
func (t *Terminal) Snapshot(out *ScreenSnapshot) error {
	if out == nil {
		return fmt.Errorf("terminal: nil screen snapshot")
	}
	t.rsMu.Lock()
	t.mu.Lock()
	if t.term == nil || t.rs == nil {
		t.mu.Unlock()
		t.rsMu.Unlock()
		return fmt.Errorf("terminal: no screen")
	}
	if err := t.rs.BeginUpdate(t.term); err != nil {
		t.mu.Unlock()
		t.rsMu.Unlock()
		return err
	}
	t.rs.CaptureSelection()
	cursor := t.rs.Cursor()
	if t.cursorHold {
		if t.shownCursorValid && t.shownCursor.Visible {
			cursor = t.shownCursor
		} else {
			cursor.Visible = false
		}
	} else if cursor.Visible && cursor.InView {
		t.shownCursor, t.shownCursorValid = cursor, true
	}
	t.mu.Unlock()
	cols, rows := t.rs.Size()
	colors := t.rs.Colors()
	out.Cols, out.Rows = cols, rows
	out.Foreground = screenRGB(colors.Foreground)
	out.Background = screenRGB(colors.Background)
	out.CursorColor = screenRGB(colors.Cursor)
	for i, c := range colors.Palette {
		out.Palette[i] = screenRGB(c)
	}
	if cap(out.Cells) != cols*rows {
		out.Cells = make([]ScreenCell, 0, cols*rows)
	}
	if cap(out.RowKeys) < rows {
		out.RowKeys = make([]ScreenRowKey, rows)
	} else {
		out.RowKeys = out.RowKeys[:rows]
	}
	previous := out.Cells
	out.Cells = out.Cells[:0]
	runeBuf := make([]rune, 0, 8)
	t.rs.Rows()
	for y := 0; y < rows; y++ {
		if !t.rs.NextRow() {
			out.RowKeys = out.RowKeys[:y]
			break
		}
		id, gen := t.rs.RowKey()
		out.RowKeys[y] = ScreenRowKey{ID: id, Gen: gen}
		selStart, selEnd, hasSel := t.rs.RowSelection()
		for x := 0; x < cols; x++ {
			i := len(out.Cells)
			runeBuf = t.rs.CellGraphemes(x, runeBuf[:0])
			text := " "
			if len(runeBuf) > 0 {
				switch {
				case len(runeBuf) == 1 && runeBuf[0] >= ' ' && runeBuf[0] <= '~':
					text = screenASCIIStrings[runeBuf[0]]
				case i < len(previous) && screenRunesEqualString(previous[i].Text, runeBuf):
					text = previous[i].Text
				default:
					text = screenGraphemeText(runeBuf)
				}
			}
			st := t.rs.CellStyle(x)
			fg := screenColor(st.FG, out.Foreground, colors.Palette)
			bg := screenColor(st.BG, out.Background, colors.Palette)
			if st.Inverse {
				fg, bg = bg, fg
			}
			wideKind := t.rs.CellWide(x)
			wide := wideKind == vt.WideChar
			cont := wideKind == vt.SpacerTail
			out.Cells = append(out.Cells, ScreenCell{Text: text, FG: fg, BG: bg, Selected: hasSel && x >= selStart && x <= selEnd, Wide: wide, Cont: cont,
				Bold: st.Bold, Italic: st.Italic, Underline: st.Underline != 0,
				Strikethrough: st.Strikethrough, Blink: st.Blink, Faint: st.Faint,
				Invisible: st.Invisible, Overline: st.Overline})
		}
	}
	out.CursorX, out.CursorY = cursor.X, cursor.Y
	out.CursorVisible = cursor.Visible && cursor.InView
	out.CursorBlinking = cursor.Blinking
	out.CursorPassword = cursor.Password
	t.rs.Clean()
	t.rsMu.Unlock()
	return nil
}
