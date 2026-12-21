package vt

// ScrollbackRows returns how many rows the scrollback holds.
func (t *Terminal) ScrollbackRows() int {
	if t == nil || t.core == nil {
		return 0
	}
	return t.core.ScrollbackLen()
}

// KittyKeyboardFlags returns the active Kitty keyboard protocol flags.
func (t *Terminal) KittyKeyboardFlags() int {
	if t == nil || t.core == nil {
		return 0
	}
	return int(t.core.KittyKeyboard())
}

// ModifyOtherKeys reports whether xterm modifyOtherKeys level 2 is active.
func (t *Terminal) ModifyOtherKeys() bool {
	return t != nil && t.core != nil && t.core.ModifyOtherKeys() == 2
}
