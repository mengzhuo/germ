package vt

import "testing"

// Mouse reporting a program enabled inside the alternate screen is dropped
// when it leaves, while reporting enabled on the primary screen survives.
func TestGermAltScreenMouseModes(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()

	// Enabled inside the alternate screen, left behind at exit.
	term.Write([]byte("\x1b[?1049h\x1b[?1000h\x1b[?1006h"))
	if !term.MouseTracking() || !term.Mode(1006) {
		t.Fatal("mouse reporting did not turn on in the alternate screen")
	}
	term.Write([]byte("\x1b[?1049l"))
	if term.MouseTracking() || term.Mode(1006) {
		t.Fatal("alternate screen exit left mouse reporting on")
	}

	// Enabled on the primary screen, so it is not the alternate screen's to drop.
	term.Write([]byte("\x1b[?1000h\x1b[?1006h"))
	term.Write([]byte("\x1b[?1049h"))
	term.Write([]byte("\x1b[?1049l"))
	if !term.MouseTracking() || !term.Mode(1006) {
		t.Fatal("primary-screen mouse reporting was cleared by the alternate screen")
	}
}
