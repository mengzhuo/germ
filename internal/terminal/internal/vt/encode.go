package vt

import (
	"math"

	govtinput "github.com/mengzhuo/govt/input"
	govtmode "github.com/mengzhuo/govt/mode"
)

// Key identifies a key by its physical keyboard position.
type Key int32

const (
	KeyUnidentified Key = iota
	KeyBackquote
	KeyBackslash
	KeyBracketLeft
	KeyBracketRight
	KeyComma
	KeyDigit0
	KeyDigit1
	KeyDigit2
	KeyDigit3
	KeyDigit4
	KeyDigit5
	KeyDigit6
	KeyDigit7
	KeyDigit8
	KeyDigit9
	KeyEqual
	KeyIntlBackslash
	KeyIntlRo
	KeyIntlYen
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	KeyMinus
	KeyPeriod
	KeyQuote
	KeySemicolon
	KeySlash
	KeyAltLeft
	KeyAltRight
	KeyBackspace
	KeyCapsLock
	KeyContextMenu
	KeyControlLeft
	KeyControlRight
	KeyEnter
	KeyMetaLeft
	KeyMetaRight
	KeyShiftLeft
	KeyShiftRight
	KeySpace
	KeyTab
	KeyConvert
	KeyKanaMode
	KeyNonConvert
	KeyDelete
	KeyEnd
	KeyHelp
	KeyHome
	KeyInsert
	KeyPageDown
	KeyPageUp
	KeyArrowDown
	KeyArrowLeft
	KeyArrowRight
	KeyArrowUp
)

const (
	KeyEscape Key = KeyArrowUp + 1 + 41 + iota
	KeyF1
)

// Mods are Shift, Ctrl, Alt and Super at the terminal API boundary.
type Mods uint16

const (
	ModShift Mods = 1 << iota
	ModCtrl
	ModAlt
	ModSuper
)

type KeyAction int32

const (
	KeyRelease KeyAction = iota
	KeyPress
	KeyRepeat
)

type KeyEvent struct {
	Action    KeyAction
	Key       Key
	Mods      Mods
	Consumed  Mods
	Text      string
	Unshifted rune
	Composing bool
}

type KeyEncoder struct {
	modes     govtinput.ModeState
	optionAlt bool
}

func NewKeyEncoder() (*KeyEncoder, error) { return &KeyEncoder{}, nil }
func (e *KeyEncoder) Free()               { *e = KeyEncoder{} }

// KeyEncoderOptions configures a KeyEncoder without a Terminal.
type KeyEncoderOptions struct {
	CursorKeyApplication bool
	KeypadKeyApplication bool
	ModifyOtherKeys      bool
	KittyFlags           uint8
	OptionAsAlt          bool
}

// SetOptions sets the modes the encoder encodes with.
func (e *KeyEncoder) SetOptions(o KeyEncoderOptions) {
	e.modes.ApplicationCursor = o.CursorKeyApplication
	e.modes.ApplicationKeypad = o.KeypadKeyApplication
	e.modes.ModifyOtherKeys = 0
	if o.ModifyOtherKeys {
		e.modes.ModifyOtherKeys = 1
	}
	e.modes.KittyKeyboard = o.KittyFlags
	e.optionAlt = o.OptionAsAlt
}

func inputMods(m Mods) govtinput.Modifiers {
	var out govtinput.Modifiers
	if m&ModShift != 0 {
		out |= govtinput.ModShift
	}
	if m&ModCtrl != 0 {
		out |= govtinput.ModCtrl
	}
	if m&ModAlt != 0 {
		out |= govtinput.ModAlt
	}
	if m&ModSuper != 0 {
		out |= govtinput.ModSuper
	}
	return out
}

func (e *KeyEncoder) Sync(t *Terminal, optionAsAlt bool) {
	e.optionAlt = optionAsAlt
	if t != nil && t.core != nil {
		e.modes = t.core.ModeState()
	} else {
		e.modes = govtinput.ModeState{}
	}
}

var specialKeys = map[Key]govtinput.Key{
	KeyArrowUp: govtinput.KeyUp, KeyArrowDown: govtinput.KeyDown, KeyArrowRight: govtinput.KeyRight,
	KeyArrowLeft: govtinput.KeyLeft, KeyHome: govtinput.KeyHome, KeyEnd: govtinput.KeyEnd,
	KeyInsert: govtinput.KeyInsert, KeyDelete: govtinput.KeyDelete, KeyPageUp: govtinput.KeyPageUp,
	KeyPageDown: govtinput.KeyPageDown, KeyBackspace: govtinput.KeyBackspace, KeyEnter: govtinput.KeyEnter,
	KeyTab: govtinput.KeyTab, KeyEscape: govtinput.KeyEscape, KeyCapsLock: govtinput.KeyCapsLock,
	KeyContextMenu: govtinput.KeyMenu,
}

func inputAction(a KeyAction) govtinput.KeyAction {
	switch a {
	case KeyPress:
		return govtinput.KeyPress
	case KeyRepeat:
		return govtinput.KeyRepeat
	default:
		return govtinput.KeyRelease
	}
}

func keyRune(k KeyEvent) rune {
	if k.Unshifted != 0 {
		return k.Unshifted
	}
	if k.Key >= KeyA && k.Key <= KeyZ {
		return 'a' + rune(k.Key-KeyA)
	}
	if k.Key >= KeyDigit0 && k.Key <= KeyDigit9 {
		return '0' + rune(k.Key-KeyDigit0)
	}
	if k.Key == KeySpace {
		return ' '
	}
	return map[Key]rune{KeyBackquote: '`', KeyBackslash: '\\', KeyBracketLeft: '[', KeyBracketRight: ']',
		KeyComma: ',', KeyEqual: '=', KeyMinus: '-', KeyPeriod: '.', KeyQuote: '\'', KeySemicolon: ';', KeySlash: '/'}[k.Key]
}

func (e *KeyEncoder) Encode(k KeyEvent) []byte {
	if k.Composing {
		return nil
	}
	mods := inputMods(k.Mods)
	if e.optionAlt {
		// The API has one Alt bit; Option-as-Alt therefore needs no extra mapping.
	}
	key := specialKeys[k.Key]
	if k.Key >= KeyF1 && k.Key < KeyF1+24 {
		key = govtinput.KeyF1 + govtinput.Key(k.Key-KeyF1)
	}
	r := keyRune(k)
	if key != govtinput.KeyNone {
		r = 0
	}
	ev := govtinput.KeyEvent{Key: key, Rune: r, BaseRune: r, Text: k.Text, Mods: mods, Action: inputAction(k.Action)}
	if len(k.Text) > 0 {
		ev.ShiftedRune = []rune(k.Text)[0]
	}
	return govtinput.KeyEncoder{}.Encode(ev, e.modes)
}

type MouseAction int32

const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMotion
)

const (
	ButtonNone   = 0
	ButtonLeft   = 1
	ButtonRight  = 2
	ButtonMiddle = 3
	WheelUp      = 4
	WheelDown    = 5
	WheelLeft    = 6
	WheelRight   = 7
)

type MouseEncoder struct {
	modes                       govtinput.ModeState
	width, height, cellW, cellH int
	padLeft, padTop             int
	pressed                     bool
	lastX, lastY                int
	haveLast                    bool
}

func NewMouseEncoder() (*MouseEncoder, error) { return &MouseEncoder{}, nil }
func (m *MouseEncoder) Free()                 { *m = MouseEncoder{} }

func (m *MouseEncoder) Sync(t *Terminal, width, height, cellWidth, cellHeight, padLeft, padTop int, pressed bool) {
	if t != nil && t.core != nil {
		m.modes = t.core.ModeState()
	} else {
		m.modes = govtinput.ModeState{}
	}
	m.width, m.height = max(width, 1), max(height, 1)
	m.cellW, m.cellH = max(cellWidth, 1), max(cellHeight, 1)
	m.padLeft, m.padTop = max(padLeft, 0), max(padTop, 0)
	m.pressed = pressed
}

func mouseButton(button int) govtinput.MouseButton {
	switch button {
	case ButtonLeft:
		return govtinput.MouseLeft
	case ButtonRight:
		return govtinput.MouseRight
	case ButtonMiddle:
		return govtinput.MouseMiddle
	case WheelUp:
		return govtinput.MouseWheelUp
	case WheelDown:
		return govtinput.MouseWheelDown
	default:
		return govtinput.MouseNone
	}
}

func (m *MouseEncoder) Encode(action MouseAction, button int, mods Mods, x, y float32) []byte {
	if button == WheelLeft || button == WheelRight || button == 8 || button == 9 {
		return nil
	}
	col := int(math.Floor(float64((x - float32(m.padLeft)) / float32(m.cellW))))
	row := int(math.Floor(float64((y - float32(m.padTop)) / float32(m.cellH))))
	if col < 0 || row < 0 || col >= m.width/m.cellW || row >= m.height/m.cellH {
		return nil
	}
	tracking := m.modes.MouseTracking
	if action == MouseMotion {
		if m.haveLast && col == m.lastX && row == m.lastY {
			return nil
		}
		if tracking == govtmode.MouseTrackingOff || tracking == govtmode.MouseTrackingX10 ||
			(tracking == govtmode.MouseTrackingButton && !m.pressed) ||
			(tracking == govtmode.MouseTrackingDrag && !m.pressed) {
			return nil
		}
	}
	m.lastX, m.lastY, m.haveLast = col, row, true
	return govtinput.MouseEncoder{}.Encode(govtinput.MouseEvent{X: col, Y: row, Button: mouseButton(button), Action: govtinput.MouseAction(action), Mods: inputMods(mods)}, m.modes)
}

func EncodeFocus(gained bool) []byte { return govtinput.EncodeFocus(gained) }
func EncodePaste(text string, bracketed bool) []byte {
	return govtinput.EncodePaste(text, bracketed)
}

// PasteEvent is unsupported: govt does not implement Kitty clipboard events.
func (t *Terminal) PasteEvent(mimes []string) bool { return false }

func PasteIsSafe(text string) bool {
	for _, r := range text {
		if (r >= 0 && r < 32 && r != '\t') || r == 127 {
			return false
		}
	}
	return true
}
