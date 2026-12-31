package terminal

import "testing"

func TestWriteClipboardHonorsHostAndMirrors(t *testing.T) {
	var got string
	term := &Terminal{opts: Options{OnClipboardWrite: func(text string, primary bool) bool {
		got = text
		return true
	}}}
	m := &Mirror{}
	term.mirrors = []*Mirror{m}
	if !term.writeClipboard("hello", false) {
		t.Fatal("writeClipboard refused an enabled host")
	}
	if got != "hello" {
		t.Fatalf("host clipboard = %q, want hello", got)
	}
	if len(m.clipOut) != 1 || m.clipOut[0] != "hello" {
		t.Fatalf("mirror clipOut = %v", m.clipOut)
	}
	term2 := &Terminal{}
	if term2.writeClipboard("x", false) {
		t.Fatal("writeClipboard succeeded without a host")
	}
}
