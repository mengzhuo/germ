package terminal

import (
	"bytes"
	"testing"

	"github.com/mengzhuo/germ/internal/terminal/internal/vt"
)

func newProtocolTestTerminal(t *testing.T, cols, rows int) *Terminal {
	t.Helper()
	term := new(Terminal)
	core, err := vt.NewTerminal(cols, rows, vt.Effects{SemanticPrompt: term.handleSemanticPrompt})
	if err != nil {
		t.Fatal(err)
	}
	term.term = core
	t.Cleanup(core.Free)
	return term
}

func takeProtocolInput(t *testing.T, term *Terminal) []byte {
	t.Helper()
	term.in.mu.Lock()
	defer term.in.mu.Unlock()
	if term.in.count == 0 {
		t.Fatal("no queued terminal input")
	}
	return bytes.Clone(term.in.popLocked())
}

func TestProtocolSGRPixelMouse(t *testing.T) {
	term := newProtocolTestTerminal(t, 20, 10)
	term.term.Write([]byte("\x1b[?1003h\x1b[?1006h\x1b[?1016h"))

	if !term.SendMouse(MousePress, MouseButtonLeft, MouseMods{}, 3, 2, 37.75, 53.75, 20, 10, 10, 20, true) {
		t.Fatal("pixel press was not accepted")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<0;37;53M"; got != want {
		t.Fatalf("pixel press = %q, want %q", got, want)
	}
	if !term.SendMouse(MouseRelease, MouseButtonRight, MouseMods{}, 3, 2, 38.75, 54.75, 20, 10, 10, 20, false) {
		t.Fatal("pixel release was not accepted")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<2;38;54m"; got != want {
		t.Fatalf("pixel release = %q, want %q", got, want)
	}
	if !term.SendMouse(MouseMotion, MouseButtonLeft, MouseMods{}, 3, 2, 39.75, 55.75, 20, 10, 10, 20, true) {
		t.Fatal("pixel motion within one cell was deduplicated")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<32;39;55M"; got != want {
		t.Fatalf("pixel motion = %q, want %q", got, want)
	}
	if !term.SendMouse(MousePress, MouseWheelUp, MouseMods{}, 4, 2, 40, 55, 20, 10, 10, 20, false) {
		t.Fatal("pixel wheel event was not accepted")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<64;40;55M"; got != want {
		t.Fatalf("pixel wheel = %q, want %q", got, want)
	}
}

func TestProtocolCellMouseMotion(t *testing.T) {
	term := newProtocolTestTerminal(t, 20, 10)
	term.term.Write([]byte("\x1b[?1003h\x1b[?1006h"))

	if !term.SendMouse(MousePress, MouseButtonLeft, MouseMods{}, 3, 2, 37, 53, 20, 10, 10, 20, true) {
		t.Fatal("cell press was not accepted")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<0;4;3M"; got != want {
		t.Fatalf("cell press = %q, want %q", got, want)
	}
	if !term.SendMouse(MouseMotion, MouseButtonLeft, MouseMods{}, 4, 2, 47, 53, 20, 10, 10, 20, true) {
		t.Fatal("cell motion was not accepted")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<32;5;3M"; got != want {
		t.Fatalf("cell motion = %q, want %q", got, want)
	}
	if term.SendMouse(MouseMotion, MouseButtonLeft, MouseMods{}, 4, 2, 49, 55, 20, 10, 10, 20, true) {
		t.Fatal("motion within the same cell was not deduplicated")
	}
	if !term.SendMouse(MouseRelease, MouseButtonRight, MouseMods{}, 4, 2, 49, 55, 20, 10, 10, 20, false) {
		t.Fatal("cell release was not accepted")
	}
	if got, want := string(takeProtocolInput(t, term)), "\x1b[<2;5;3m"; got != want {
		t.Fatalf("cell release = %q, want %q", got, want)
	}
}

func TestProtocolModifyOtherKeysMode2(t *testing.T) {
	got := EncodeKey("shift+2", KeyModes{ModifyOtherKeys: true})
	if want := "\x1b[27;2;64~"; string(got) != want {
		t.Fatalf("shift+2 with ModifyOtherKeys = %q, want mode 2 encoding %q", got, want)
	}
}

func TestProtocolOSC133InputCapture(t *testing.T) {
	term := newProtocolTestTerminal(t, 40, 5)
	term.term.Write([]byte("\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\echo hi\x1b]133;C\x1b\\"))

	marks := term.CommandMarks()
	if len(marks) != 1 {
		t.Fatalf("got %d command marks, want 1", len(marks))
	}
	if got, want := marks[0].Command, "echo hi"; got != want {
		t.Fatalf("captured OSC 133 input = %q, want %q", got, want)
	}
}

func TestProtocolOSC133PromptDistance(t *testing.T) {
	term := newProtocolTestTerminal(t, 40, 5)
	term.term.Write([]byte("\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\echo"))

	term.mu.Lock()
	distance, ok := term.promptDistance(2, 0)
	term.mu.Unlock()
	if !ok || distance != -4 {
		t.Fatalf("prompt distance = %d, %v; want -4, true", distance, ok)
	}
}
