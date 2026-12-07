package vt

import "testing"

func TestGovtInputProtocols(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	keys, err := NewKeyEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Free()
	keys.Sync(term, false)
	if got := keys.Encode(KeyEvent{Action: KeyPress, Key: KeyA, Mods: ModCtrl, Text: "a", Unshifted: 'a'}); string(got) != "\x01" {
		t.Fatalf("ctrl-a = %q", got)
	}
	if got := EncodePaste("a\nb", true); string(got) != "\x1b[200~a\nb\x1b[201~" {
		t.Fatalf("paste = %q", got)
	}
	if got := EncodeFocus(true); string(got) != "\x1b[I" {
		t.Fatalf("focus = %q", got)
	}
	if PasteIsSafe("echo ok\nexit") {
		t.Fatal("newline paste reported safe")
	}
	if term.PasteEvent([]string{"text/plain"}) {
		t.Fatal("unsupported Kitty paste event reported sent")
	}
}

func TestGovtMouseEncoding(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	mouse, err := NewMouseEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer mouse.Free()
	mouse.Sync(term, 800, 480, 10, 20, 0, 0, false)
	if got := mouse.Encode(MousePress, ButtonLeft, 0, 15, 25); got != nil {
		t.Fatalf("mouse with tracking off = %q", got)
	}
	term.Write([]byte("\x1b[?1000h\x1b[?1006h"))
	mouse.Sync(term, 800, 480, 10, 20, 0, 0, false)
	if got := mouse.Encode(MousePress, ButtonLeft, 0, 15, 25); string(got) != "\x1b[<0;2;2M" {
		t.Fatalf("SGR mouse = %q", got)
	}
}
