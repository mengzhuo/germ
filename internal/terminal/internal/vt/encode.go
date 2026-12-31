package vt

import (
	"math"

	"github.com/mengzhuo/govt"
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
		e.modes.ModifyOtherKeys = 2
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

func specialKey(k Key) govtinput.Key {
	switch k {
	case KeyArrowUp:
		return govtinput.KeyUp
	case KeyArrowDown:
		return govtinput.KeyDown
	case KeyArrowRight:
		return govtinput.KeyRight
	case KeyArrowLeft:
		return govtinput.KeyLeft
	case KeyHome:
		return govtinput.KeyHome
	case KeyEnd:
		return govtinput.KeyEnd
	case KeyInsert:
		return govtinput.KeyInsert
	case KeyDelete:
		return govtinput.KeyDelete
	case KeyPageUp:
		return govtinput.KeyPageUp
	case KeyPageDown:
		return govtinput.KeyPageDown
	case KeyBackspace:
		return govtinput.KeyBackspace
	case KeyEnter:
		return govtinput.KeyEnter
	case KeyTab:
		return govtinput.KeyTab
	case KeyEscape:
		return govtinput.KeyEscape
	case KeyCapsLock:
		return govtinput.KeyCapsLock
	case KeyContextMenu:
		return govtinput.KeyMenu
	}
	return govtinput.KeyNone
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
	switch k.Key {
	case KeyBackquote:
		return '`'
	case KeyBackslash:
		return '\\'
	case KeyBracketLeft:
		return '['
	case KeyBracketRight:
		return ']'
	case KeyComma:
		return ','
	case KeyEqual:
		return '='
	case KeyMinus:
		return '-'
	case KeyPeriod:
		return '.'
	case KeyQuote:
		return '\''
	case KeySemicolon:
		return ';'
	case KeySlash:
		return '/'
	}
	return 0
}

func (e *KeyEncoder) Encode(k KeyEvent) []byte {
	if k.Composing {
		return nil
	}
	mods := inputMods(k.Mods)
	if e.optionAlt {
		// The API has one Alt bit; Option-as-Alt therefore needs no extra mapping.
	}
	key := specialKey(k.Key)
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
	sgrPixels                   bool
	last                        govtinput.MouseCell
}

func NewMouseEncoder() (*MouseEncoder, error) { return &MouseEncoder{}, nil }
func (m *MouseEncoder) Free()                 { *m = MouseEncoder{} }

func (m *MouseEncoder) Sync(t *Terminal, width, height, cellWidth, cellHeight, padLeft, padTop int, pressed bool) {
	if t != nil && t.core != nil {
		m.modes = t.core.ModeState()
	} else {
		m.modes = govtinput.ModeState{}
	}
	m.sgrPixels = t != nil && t.Mode(Mode(1016))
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
		if tracking == govtmode.MouseTrackingOff || tracking == govtmode.MouseTrackingX10 ||
			(tracking == govtmode.MouseTrackingButton && !m.pressed) ||
			(tracking == govtmode.MouseTrackingDrag && !m.pressed) {
			return nil
		}
	}
	format := govtinput.MouseFormatDefault
	if m.sgrPixels {
		format = govtinput.MouseFormatSGRPixels
	}
	ev := govtinput.MouseEvent{X: int(x), Y: int(y), Button: mouseButton(button), Action: govtinput.MouseAction(action), Mods: inputMods(mods)}
	opts := govtinput.MouseOptions{
		LastCell: &m.last,
		Geometry: govtinput.MouseGeometry{
			Width: m.width, Height: m.height,
			CellWidth: m.cellW, CellHeight: m.cellH,
			PaddingLeft: m.padLeft, PaddingTop: m.padTop,
		},
		Format:           format,
		AnyButtonPressed: m.pressed,
	}
	return govtinput.MouseEncoder{}.EncodeWith(ev, m.modes, opts)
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

// CellIsOSC133Input reports whether ref contains shell input between OSC 133;B
// and OSC 133;C. govt retains that semantic state on each printed cell.
func (t *Terminal) CellIsOSC133Input(ref GridRef) bool {
	c, ok := t.cell(ref)
	return ok && c.Semantic == govt.SemanticInput
}
