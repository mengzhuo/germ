package app

import (
	"io"
	"sync"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/mengzhuo/germ/internal/terminal"
)

// gioCaptureConn is a terminal Conn that records the bytes the terminal
// sends to the program, without needing a process or a window.
type gioCaptureConn struct {
	r   *io.PipeReader
	w   *io.PipeWriter
	mu  sync.Mutex
	got []byte
}

func (c *gioCaptureConn) Read(p []byte) (int, error) { return c.r.Read(p) }
func (c *gioCaptureConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.got = append(c.got, p...)
	c.mu.Unlock()
	return len(p), nil
}
func (c *gioCaptureConn) Close() error {
	c.w.Close()
	return c.r.Close()
}
func (c *gioCaptureConn) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.got)
}

func newGioTextHarness(t *testing.T) (*gioState, *input.Router, *gioCaptureConn) {
	t.Helper()
	st, r := newGioInputHarness(t)
	pr, pw := io.Pipe()
	conn := &gioCaptureConn{r: pr, w: pw}
	term, err := terminal.New(terminal.Options{Conn: conn})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { term.Close() })
	term.Resize(20, 5)
	st.a.mu.Lock()
	st.a.tabs[0].term = term
	st.a.mu.Unlock()
	for range 3 {
		gioInputFrame(t, st, r)
	}
	return st, r, conn
}

func waitGioText(t *testing.T, c *gioCaptureConn, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for c.text() != want {
		if time.Now().After(deadline) {
			t.Fatalf("terminal received %q, want %q", c.text(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func gioQueueText(r *input.Router, name key.Name, mods key.Modifiers, text string, start, end int) {
	r.Queue(
		key.Event{Name: name, Modifiers: mods, State: key.Press},
		key.EditEvent{Range: key.Range{Start: start, End: end}, Text: text},
		key.SelectionEvent{Start: start + len([]rune(text)), End: start + len([]rune(text))},
	)
}

// TestGioAtIsTypedOnce is the regression for Shift+2: Gio reports the key
// twice, once as key.Event{Name: '@'} and once as EditEvent{Text: '@'}.
// Only the EditEvent is text; forwarding both made the terminal print @@.
func TestGioAtIsTypedOnce(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	gioQueueText(r, "@", key.ModShift, "@", 0, 0)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "@")
	if es := r.EditorState(); es.Selection.Range != (key.Range{Start: 1, End: 1}) || es.Snippet.Text != "@" {
		t.Fatalf("router IME state = selection %+v snippet %+v, want selection 1..1 snippet @", es.Selection.Range, es.Snippet)
	}
	// Give a wrongly queued key.Event time to reach the terminal too.
	time.Sleep(20 * time.Millisecond)
	if got := conn.text(); got != "@" {
		t.Fatalf("typing @ sent %q, want a single @", got)
	}
}

// TestGioShiftedLetterIsTypedOnce covers the same double path for a shifted
// letter: Gio names the key "A" and sends EditEvent "A" for the same press.
func TestGioShiftedLetterIsTypedOnce(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	gioQueueText(r, "A", key.ModShift, "A", 0, 0)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "A")
}

// TestGioIMECommitsCandidateOnce walks the preedit of n -> ni -> 你 exactly
// as Gio's Windows IME emits it (EditEvent then CompositionEvent, then a
// SelectionEvent). The terminal must see neither preedit, then 你 once.
func TestGioIMECommitsCandidateOnce(t *testing.T) {
	st, r, conn := newGioTextHarness(t)

	// First preedit: n.
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 0}, Text: "n"},
		key.CompositionEvent{Start: 0, End: 1},
		key.SelectionEvent{Start: 1, End: 1},
	)
	gioInputFrame(t, st, r)
	if got := conn.text(); got != "" {
		t.Fatalf("IME preedit reached the terminal: %q", got)
	}
	if es := r.EditorState(); es.Selection.Range != (key.Range{Start: 1, End: 1}) || es.Snippet.Text != "n" {
		t.Fatalf("router IME state = selection %+v snippet %+v, want selection 1..1 snippet n", es.Selection.Range, es.Snippet)
	}

	// Replacement preedit: ni replaces the range n occupied.
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 1}, Text: "ni"},
		key.CompositionEvent{Start: 0, End: 2},
		key.SelectionEvent{Start: 2, End: 2},
	)
	gioInputFrame(t, st, r)
	if got := conn.text(); got != "" {
		t.Fatalf("IME preedit reached the terminal: %q", got)
	}

	// Commit the candidate: ni becomes 你, then the composition ends.
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 2}, Text: "你"},
		key.CompositionEvent{Start: -1, End: -1},
		key.SelectionEvent{Start: 1, End: 1},
	)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "你")
	if es := r.EditorState(); es.Selection.Range != (key.Range{Start: 1, End: 1}) || es.Snippet.Text != "你" {
		t.Fatalf("after commit: selection %+v snippet %+v, want selection 1..1 snippet 你", es.Selection.Range, es.Snippet)
	}
}

// TestGioIMECancelDoesNotCommit checks a composition that ends without a
// new edit (cancelled) does not leak its last preview into the terminal.
func TestGioIMECancelDoesNotCommit(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 0}, Text: "ni"},
		key.CompositionEvent{Start: 0, End: 2},
		key.SelectionEvent{Start: 2, End: 2},
	)
	gioInputFrame(t, st, r)
	r.Queue(key.CompositionEvent{Start: -1, End: -1})
	gioInputFrame(t, st, r)
	time.Sleep(20 * time.Millisecond)
	if got := conn.text(); got != "" {
		t.Fatalf("cancelled IME composition sent %q", got)
	}
}

// TestGioPlainTextThenIME checks ordinary typed characters and a Chinese
// candidate sharing one frame: only the ordinary character is sent right
// away, the preedit is held, and the candidate follows after commit.
func TestGioPlainTextThenIME(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 0}, Text: "a"},
		key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "n"},
		key.CompositionEvent{Start: 1, End: 2},
		key.SelectionEvent{Start: 2, End: 2},
	)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "a")
	if got := conn.text(); got != "a" {
		t.Fatalf("preedit leaked behind plain text: %q", got)
	}
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 1, End: 2}, Text: "你"},
		key.CompositionEvent{Start: -1, End: -1},
		key.SelectionEvent{Start: 2, End: 2},
	)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "a你")
}

// TestGioModifierKeysStillUseKeyEvents checks that the editable-text filter
// did not take named and modifier keys away from the terminal.
func TestGioModifierKeysStillUseKeyEvents(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	r.Queue(key.Event{Name: "C", Modifiers: key.ModCtrl, State: key.Press})
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "\x03")
	r.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	r.Queue(key.EditEvent{Text: " "})
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "\x03 ")
	r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "\x03 \r")
}

// TestGioIMECommitAndNextCompositionInOneFrame covers a Windows IME message
// that both commits 你 and starts the next preedit h. 你 is sent once, h is
// held, and the next commit adds 好 without repeating 你.
func TestGioIMECommitAndNextCompositionInOneFrame(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 0}, Text: "ni"},
		key.CompositionEvent{Start: 0, End: 2},
		key.SelectionEvent{Start: 2, End: 2},
	)
	gioInputFrame(t, st, r)
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 0, End: 2}, Text: "你"},
		key.CompositionEvent{Start: -1, End: -1},
		key.SelectionEvent{Start: 1, End: 1},
		key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "h"},
		key.CompositionEvent{Start: 2, End: 3},
		key.SelectionEvent{Start: 3, End: 3},
	)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "你")
	time.Sleep(20 * time.Millisecond)
	if got := conn.text(); got != "你" {
		t.Fatalf("next preedit leaked: %q", got)
	}
	r.Queue(
		key.EditEvent{Range: key.Range{Start: 1, End: 2}, Text: "好"},
		key.CompositionEvent{Start: -1, End: -1},
		key.SelectionEvent{Start: 2, End: 2},
	)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "你好")
}

// TestGioLowercaseLetterIsTypedOnce covers an unshifted letter: Gio names the
// key "A" (the layout's upper-case key name) but the text is EditEvent "a".
func TestGioLowercaseLetterIsTypedOnce(t *testing.T) {
	st, r, conn := newGioTextHarness(t)
	gioQueueText(r, "A", 0, "a", 0, 0)
	gioInputFrame(t, st, r)
	waitGioText(t, conn, "a")
	time.Sleep(20 * time.Millisecond)
	if got := conn.text(); got != "a" {
		t.Fatalf("typing a sent %q, want a single a", got)
	}
}
