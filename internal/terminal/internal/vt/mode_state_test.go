package vt

import "testing"

func TestModeSliceDefaultAndReset(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetModeDefault(ModeGraphemes, true)
	if !term.Mode(ModeGraphemes) {
		t.Fatal("default mode was not applied")
	}
	term.SetMode(ModeGraphemes, false)
	if term.Mode(ModeGraphemes) {
		t.Fatal("explicit mode did not override default")
	}
	term.Reset()
	if !term.Mode(ModeGraphemes) {
		t.Fatal("Reset did not restore default mode")
	}
}
