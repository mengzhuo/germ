package app

// Text entered through the keyboard and an input method is two different
// event streams in Gio. Printable keys also arrive as key.Events (named with
// the produced character); IME preedit arrives as EditEvents before the
// composition is settled. The terminal takes text only from EditEvents and
// never forwards a printable key.Event, otherwise '@' (or any shifted key)
// is sent twice. While a composition is active its preview is held back;
// only the committed text is written to the terminal.

import (
	"strings"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/mengzhuo/germ/internal/terminal"
)

// gioIMEState is both the IME edit state and a small shadow of the text the
// platform input method thinks it is editing. Gio's Windows IME needs
// SelectionCmd and SnippetCmd (see syncGioIME) to keep composition alive;
// the shadow supplies the rune range and text for them. It is not the
// terminal's input line: the terminal itself remains the source of truth.
type gioIMEState struct {
	composing bool     // a preedit composition is active
	dirty     bool     // an EditEvent arrived since the last CompositionEvent
	preview   string   // current preedit, or the candidate about to commit
	pending   []string // plain text edits not yet flushed to the terminal
	text      []rune
	sel       key.Range
}

// imeTextActive reports whether the Gio terminal input owns the keyboard.
func (st *gioState) imeTextActive() bool {
	return st.settings == nil && !st.menuOpen && st.activeTerminal() != nil
}

// gioKeyTypesText reports whether a key.Event is only the platform's
// notification that text was produced. That text arrives in a matching
// key.EditEvent; forwarding the key.Event as well would duplicate it.
func gioKeyTypesText(e key.Event) bool {
	if e.Modifiers&(key.ModCtrl|key.ModAlt|key.ModSuper) != 0 {
		return false
	}
	switch e.Name {
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
		key.NameReturn, key.NameEnter, key.NameEscape, key.NameHome, key.NameEnd,
		key.NameDeleteBackward, key.NameDeleteForward, key.NamePageUp, key.NamePageDown,
		key.NameTab, key.NameBack, key.NameCommand:
		return false
	case key.NameSpace:
		return true
	}
	r := []rune(string(e.Name))
	return len(r) == 1 && unicode.IsPrint(r[0])
}

// imeEdit consumes one edit the platform reports. edit.Text replaces edit.Range
// in the shadow text; the terminal receives it only once it is committed.
func (st *gioState) imeEdit(term *terminal.Terminal, ed key.EditEvent) {
	st.ime.replace(ed.Range, ed.Text)
	st.ime.dirty = true
	if st.ime.composing {
		st.ime.preview = ed.Text
		return
	}
	st.ime.pending = append(st.ime.pending, ed.Text)
}

// imeComposition follows the composition range. A non-negative range starts or
// extends preedit; Gio emits {-1,-1} when composition has ended (committed or
// cancelled). dirty says whether an EditEvent arrived since the last range.
func (st *gioState) imeComposition(term *terminal.Terminal, ev key.CompositionEvent) {
	if ev.Start < 0 || ev.End < 0 {
		if st.ime.composing {
			if st.ime.dirty {
				st.sendIMEText(term, st.ime.preview)
			}
			st.ime.preview = ""
			st.ime.composing = false
			st.ime.dirty = false
		}
		st.flushIMEPending(term)
		return
	}
	if !st.ime.composing {
		// The EditEvent immediately before the first composition range is the
		// first preedit. Earlier pending edits are ordinary text: flush them.
		if n := len(st.ime.pending); n > 0 {
			st.ime.preview = st.ime.pending[n-1]
			st.ime.pending = st.ime.pending[:n-1]
		}
		st.ime.composing = true
		st.flushIMEPending(term)
	}
	st.ime.dirty = false
}

// sendIMEText queues committed text, if any.
func (st *gioState) sendIMEText(term *terminal.Terminal, text string) {
	if term != nil && text != "" {
		term.Send([]byte(text))
	}
}

// flushIMEPending sends the ordinary (non-preedit) EditEvents queued so far.
func (st *gioState) flushIMEPending(term *terminal.Terminal) {
	if len(st.ime.pending) == 0 {
		return
	}
	var b strings.Builder
	for _, s := range st.ime.pending {
		b.WriteString(s)
	}
	st.ime.pending = st.ime.pending[:0]
	st.sendIMEText(term, b.String())
}

// flushIMEText flushes plain text. An unfinished composition is deliberately
// not flushed: it is only a preview.
func (st *gioState) flushIMEText(term *terminal.Terminal) {
	if !st.ime.composing {
		st.flushIMEPending(term)
	}
}

// replace mirrors Gio's editorState.Replace so that the shadow text and the
// selection range agree with the platform IME's snapshot.
func (s *gioIMEState) replace(r key.Range, text string) {
	if r.Start > r.End {
		r.Start, r.End = r.End, r.Start
	}
	if r.Start < 0 {
		r.Start = 0
	}
	if r.End > len(s.text) {
		r.End = len(s.text)
	}
	if r.Start > len(s.text) {
		r.Start = len(s.text)
	}
	insert := []rune(text)
	next := make([]rune, 0, len(s.text)-(r.End-r.Start)+len(insert))
	next = append(next, s.text[:r.Start]...)
	next = append(next, insert...)
	next = append(next, s.text[r.End:]...)
	s.text = next
	newEnd := r.Start + len(insert)
	adjust := func(pos int) int {
		switch {
		case newEnd < pos && pos <= r.End:
			return newEnd
		case r.End < pos:
			return pos + newEnd - r.End
		}
		return pos
	}
	s.sel.Start = adjust(s.sel.Start)
	s.sel.End = adjust(s.sel.End)
}

// syncGioIME tells Gio where the terminal caret is and keeps its IME editor
// snapshot synchronized with the shadow text. Without SelectionCmd the
// candidate window is anchored at the window origin, and Gio would lose or
// cancel an active composition after a frame copies the zero state back.
func (st *gioState) syncGioIME(gtx layout.Context) {
	caret := key.Caret{Ascent: 1, Descent: 1}
	if st.cellW > 0 && st.cellH > 0 && st.snap.Cols > 0 {
		x := st.termLeft + int(float32(st.snap.CursorX)*st.cellW)
		baseline := float32(st.termTop) + float32(st.snap.CursorY+1)*st.cellH
		caret = key.Caret{
			Pos:     f32.Pt(float32(x), baseline),
			Ascent:  st.cellH * 0.8,
			Descent: st.cellH * 0.2,
		}
	}
	gtx.Execute(key.SelectionCmd{Tag: &st.keyTag, Range: st.ime.sel, Caret: caret})
	gtx.Execute(key.SnippetCmd{Tag: &st.keyTag, Snippet: key.Snippet{
		Range: key.Range{Start: 0, End: len(st.ime.text)},
		Text:  string(st.ime.text),
	}})
}
