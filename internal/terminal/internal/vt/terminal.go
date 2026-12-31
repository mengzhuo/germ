package vt

import (
	"bytes"
	"errors"
	"strings"
	"sync/atomic"

	"github.com/mengzhuo/govt"
	govtselection "github.com/mengzhuo/govt/selection"
)

// Terminal holds the emulator, its scrollback, cursor and modes. Its caller
// serializes access, as govt.Terminal is not safe for concurrent use.
type Terminal struct {
	core       *govt.Terminal
	effects    Effects
	defaults   TermColors
	cellW      int
	cellH      int
	scrollback int
	// scrollbackRows, when positive, is the row cap and wins over the byte
	// budget; SetScrollback resets it to zero.
	scrollbackRows int
	modeVersion    uint64
	modes          []modeState
	defaultMode    []modeState
	selection      *govtselection.Selection
	rectSelect     *Selection
	held           bool
	promptInput    bool
	// oscPending holds an OSC 133 sequence split across writes.
	oscPending []byte
	// altScreen is whether the last write ended on the alternate screen;
	// altMouse records that mouse reporting was turned on there, so leaving
	// it can drop state the program did not restore.
	altScreen bool
	altMouse  bool
}

// GhosttyMouseShape values returned by Terminal.MouseShape. The pure-Go
// backend does not interpret OSC 22 yet, so MouseShape always reports
// MouseShapeDefault.
const (
	MouseShapeDefault = iota
	MouseShapeContextMenu
	MouseShapeHelp
	MouseShapePointer
	MouseShapeProgress
	MouseShapeWait
	MouseShapeCell
	MouseShapeCrosshair
	MouseShapeText
	MouseShapeVerticalText
	MouseShapeAlias
	MouseShapeCopy
	MouseShapeMove
	MouseShapeNoDrop
	MouseShapeNotAllowed
	MouseShapeGrab
	MouseShapeGrabbing
	MouseShapeAllScroll
	MouseShapeColResize
	MouseShapeRowResize
	MouseShapeNResize
	MouseShapeEResize
	MouseShapeSResize
	MouseShapeWResize
	MouseShapeNEResize
	MouseShapeNWResize
	MouseShapeSEResize
	MouseShapeSWResize
	MouseShapeEWResize
	MouseShapeNSResize
	MouseShapeNESWResize
	MouseShapeNWSEResize
	MouseShapeZoomIn
	MouseShapeZoomOut
)

// ClipboardRead is a program's request to read the clipboard.
type ClipboardRead struct {
	Mimes       []string
	List        bool
	Primary     bool
	Granted     bool
	CanRemember bool
}

// ClipboardReply answers a ClipboardRead.
type ClipboardReply struct {
	Contents  map[string][]byte
	Available []string
	Deferred  *DeferredClipboardRead
}

// Effects are requests the emulator makes of its embedder while processing
// output. They run during Terminal.Write and must not call Write.
type Effects struct {
	WritePTY     func(p []byte)
	Bell         func()
	TitleChanged func()
	PwdChanged   func()
	RenderHold   func(held bool)
	// SyncOutput reports every change of synchronized output (mode 2026),
	// including a change that starts and ends within one Write. RenderHold
	// reports only the state each Write leaves.
	SyncOutput func(on bool)
	// CursorVisibility reports each change of DEC mode 25 while a Write is
	// parsed.
	CursorVisibility func(visible bool)
	Clipboard        func(text string, primary bool) bool
	ClipboardRead    func(req ClipboardRead) (reply ClipboardReply, answer ClipboardAnswer)
	Size             func() (cols, rows, cellWidth, cellHeight int)
	Dark             func() bool
	Notify           func(title, body string)
	Progress         func(state, progress int)
	// SemanticPrompt reports an OSC 133 shell integration boundary.
	SemanticPrompt func(SemanticPrompt)
}

// NewTerminal makes a terminal of cols columns and rows rows.
func NewTerminal(cols, rows int, effects Effects) (*Terminal, error) {
	if !Loaded() {
		return nil, errors.New("govt is not available")
	}
	t := &Terminal{
		effects: effects, cellW: 8, cellH: 16, scrollback: 10 << 20,
	}
	t.core = t.newCore(clamp16(cols), clamp16(rows), t.scrollback)
	return t, nil
}

// cellBytes is the room govt reserves per cell; cellfill's kernels use the
// same 56-byte stride. The public setting is a byte budget, govt's cap is rows.
const cellBytes = 56

// scrollbackRows turns a byte budget into govt's row cap for cols columns.
// The old approximation divided by 80 whatever the width was, so a 16 MB
// setting asked for ~200k rows at 120 columns: 1.3 GB of cells.
func scrollbackRows(bytes, cols int) int {
	if bytes <= 0 || cols <= 0 {
		return 0
	}
	if rows := bytes / (cols * cellBytes); rows > 0 {
		return rows
	}
	return 1
}

func (t *Terminal) newCore(cols, rows, scrollback int) *govt.Terminal {
	switch {
	case t.scrollbackRows > 0:
		// A row cap needs no width: it is the same at every size.
		scrollback = t.scrollbackRows
	case scrollback > 0:
		scrollback = scrollbackRows(scrollback, cols)
	case scrollback == 0:
		scrollback = -1 // govt uses zero for its default, negative for none.
	}
	return govt.New(govt.Options{
		Cols: cols, Rows: rows, MaxScrollback: scrollback,
		Callbacks: govt.Callbacks{
			Title: func(string) {
				if t.effects.TitleChanged != nil {
					t.effects.TitleChanged()
				}
			},
			Bell: func() {
				if t.effects.Bell != nil {
					t.effects.Bell()
				}
			},
			Pwd: func(string) {
				if t.effects.PwdChanged != nil {
					t.effects.PwdChanged()
				}
			},
			Notification: func(title, body string) {
				if t.effects.Notify != nil {
					t.effects.Notify(title, body)
				}
			},
			Clipboard: func(selection string, data []byte) {
				if t.effects.Clipboard != nil {
					t.effects.Clipboard(string(data), strings.Contains(selection, "p"))
				}
			},
			ClipboardQuery: t.clipboardQuery,
			SynchronizedOutput: func(on bool) {
				if t.effects.SyncOutput != nil {
					t.effects.SyncOutput(on)
				}
			},
			CursorVisibility: func(visible bool) {
				if t.effects.CursorVisibility != nil {
					t.effects.CursorVisibility(visible)
				}
			},
		},
	})
}

func (t *Terminal) clipboardQuery(selection string) ([]byte, bool) {
	if t.effects.ClipboardRead == nil {
		return nil, false
	}
	req := ClipboardRead{Mimes: []string{"text/plain"}, Primary: strings.Contains(selection, "p")}
	reply, answer := t.effects.ClipboardRead(req)
	switch answer {
	case ClipboardAnswered:
		if data := reply.Contents["text/plain"]; len(data) > 0 {
			return data, true
		}
	case ClipboardDeferred:
		if reply.Deferred != nil {
			reply.Deferred.primary = req.Primary
			reply.Deferred.mimes = req.Mimes
			reply.Deferred.prefix = []byte("\x1b]52;" + selection + ";")
			reply.Deferred.terminator = []byte("\x1b\\")
			reply.Deferred.refusal = []byte("\x1b]52;" + selection + ";\x1b\\")
		}
	}
	return nil, false
}

// Free releases the adapter. Repeated calls and later writes are harmless.
func (t *Terminal) Free() {
	if t == nil {
		return
	}
	t.core = nil
	t.selection = nil
	t.rectSelect = nil
}

// Write processes program output and forwards terminal query responses.
func (t *Terminal) Write(p []byte) {
	if t == nil || t.core == nil || len(p) == 0 {
		return
	}
	wasAlt := t.altScreen
	mouseWasOn := t.core.ModeState().MouseTracking != 0
	t.modeVersion++
	wasHeld := t.held
	t.writeSemantic(p)
	if alt := t.core.UsingAltScreen(); alt != wasAlt {
		if alt {
			t.altMouse = !mouseWasOn
		} else {
			if t.altMouse {
				// Some full-screen programs enable mouse reporting and leave
				// the alternate screen without turning it off. Dropping that
				// state keeps a shell prompt from receiving SGR reports and
				// echoing them as text. Reporting enabled before entering the
				// alternate screen is left alone.
				t.core.WriteString("\x1b[?9l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1005l\x1b[?1006l\x1b[?1015l\x1b[?1016l")
				t.modeVersion++
			}
			t.altMouse = false
		}
		t.altScreen = alt
	}
	t.held = t.core.SynchronizedOutput()
	if wasHeld != t.held && t.effects.RenderHold != nil {
		t.effects.RenderHold(t.held)
	}
	if response := t.core.TakeResponses(); len(response) > 0 && t.effects.WritePTY != nil {
		if !xtversionReply.Load() {
			response = stripXTVERSIONReplies(response)
		}
		if len(response) > 0 {
			t.effects.WritePTY(response)
		}
	}
}

// xtversionReply controls the emulator's answer to an XTVERSION query. An
// answer is a DCS sequence, and shell line editors do not parse DCS: a reply
// that arrives after the asking program exited is typed into the command line
// as text. Apps decide; a library answers unless told otherwise.
var xtversionReply = func() *atomic.Bool {
	b := new(atomic.Bool)
	b.Store(true)
	return b
}()

// SetXTVERSIONReply turns the answer to an XTVERSION query on or off.
func SetXTVERSIONReply(on bool) { xtversionReply.Store(on) }

var (
	xtversionStart = []byte("\x1bP>|")
	xtversionEnd   = []byte("\x1b\\")
)

// stripXTVERSIONReplies removes complete XTVERSION answers from a batch of
// query responses, leaving the others (device attributes, capability reports)
// untouched. An incomplete answer is kept, so nothing is lost mid-sequence.
func stripXTVERSIONReplies(p []byte) []byte {
	out := make([]byte, 0, len(p))
	for len(p) > 0 {
		start := bytes.Index(p, xtversionStart)
		if start < 0 {
			break
		}
		rest := p[start+len(xtversionStart):]
		end := bytes.Index(rest, xtversionEnd)
		if end < 0 {
			break
		}
		out = append(out, p[:start]...)
		p = rest[end+len(xtversionEnd):]
	}
	return append(out, p...)
}

// Resize sets the screen size and cell metrics in pixels.
func (t *Terminal) Resize(cols, rows, cellWidth, cellHeight int) error {
	if t == nil || t.core == nil {
		return nil
	}
	t.core.Resize(clamp16(cols), clamp16(rows))
	t.cellW, t.cellH = max(cellWidth, 1), max(cellHeight, 1)
	t.modeVersion++
	return nil
}

func (t *Terminal) Size() (cols, rows int) {
	if t == nil || t.core == nil {
		return 0, 0
	}
	return t.core.Size()
}

// Cursor returns the cursor in the active screen, at the bottom of scrollback.
func (t *Terminal) Cursor() (x, y int) {
	if t == nil || t.core == nil {
		return 0, 0
	}
	c := t.core.Cursor()
	return c.X, c.Y
}

// CursorVisible reports whether the program shows the cursor.
func (t *Terminal) CursorVisible() bool {
	if t == nil || t.core == nil {
		return false
	}
	return t.core.Cursor().Visible
}

func (t *Terminal) Reset() {
	if t == nil || t.core == nil {
		return
	}
	t.core.Reset()
	t.modeVersion++
	t.modes = append(t.modes[:0], t.defaultMode...)
	t.selection = nil
	t.rectSelect = nil
	t.held = false
	t.promptInput = false
}

func govtRGB(c RGB) govt.Color { return govt.RGBColor(c.R, c.G, c.B) }

// SetColors sets the default colors and optional 256-color palette.
func (t *Terminal) SetColors(fg, bg RGB, cursor *RGB, palette *[256]RGB) {
	if t == nil || t.core == nil {
		return
	}
	cursorColor := govt.ColorDefault
	if cursor != nil {
		cursorColor = govtRGB(*cursor)
	}
	t.core.SetDefaultColors(govtRGB(fg), govtRGB(bg), cursorColor)
	if palette != nil {
		var p govt.Palette
		for i, c := range palette {
			p[i] = govtRGB(c)
		}
		t.core.SetPalette(p)
	}
	t.defaults = TermColors{Foreground: fg, Background: bg, HasForeground: true, HasBackground: true, HasCursor: cursor != nil}
	if cursor != nil {
		t.defaults.Cursor = *cursor
	}
	if palette != nil {
		t.defaults.Palette = *palette
	} else {
		for i, c := range t.core.PaletteSnapshot() {
			r, g, b := c.RGB()
			t.defaults.Palette[i] = RGB{r, g, b}
		}
	}
}

// SetScrollbackRows sets the scrollback row cap, which the core applies
// directly: a hundred-line budget stays a hundred lines at any width. Zero
// disables scrollback at this boundary.
func (t *Terminal) SetScrollbackRows(n int) {
	if t == nil || t.core == nil {
		return
	}
	t.scrollbackRows = max(0, n)
	t.scrollback = 0
	if t.core.Revision() != 1 {
		// The public terminal sets this before any output; never discard a
		// running program's history.
		t.core.SetScrollbackMaxRows(t.scrollbackRows)
		return
	}
	cols, rows := t.core.Size()
	t.core = t.newCore(cols, rows, 0)
}

// SetScrollback sets the scrollback byte budget, which newCore converts to a
// row cap for the screen's width. Zero disables scrollback at this boundary.
func (t *Terminal) SetScrollback(n int) {
	if t == nil || t.core == nil {
		return
	}
	t.scrollbackRows = 0
	t.scrollback = max(0, n)
	if t.core.Revision() != 1 {
		// The public terminal sets this before any output. govt v0.3.0 has
		// no live setter, so never discard a running program's history.
		return
	}
	cols, rows := t.core.Size()
	t.core = t.newCore(cols, rows, t.scrollback)
}

// SetTerminfoName is accepted for API compatibility. govt reports its own
// fixed capabilities and has no terminfo-name option.
func (t *Terminal) SetTerminfoName(name string) {}

// CursorStyle is the shape of the cursor.
type CursorStyle int32

const (
	CursorBar CursorStyle = iota
	CursorBlock
	CursorUnderline
	CursorBlockHollow
)

func (t *Terminal) SetDefaultCursor(s CursorStyle, blink bool) {
	if t == nil || t.core == nil {
		return
	}
	style := govt.CursorBlock
	switch s {
	case CursorBar:
		style = govt.CursorBar
	case CursorUnderline:
		style = govt.CursorUnderline
	case CursorBlockHollow:
		style = govt.CursorBlockHollow
	}
	t.core.SetDefaultCursor(style, blink)
}

func (t *Terminal) Title() string {
	if t == nil || t.core == nil {
		return ""
	}
	return t.core.Title()
}

func (t *Terminal) Pwd() string {
	if t == nil || t.core == nil {
		return ""
	}
	return t.core.Pwd()
}

// Mode is a DEC private mode, or an ANSI mode with bit 15 set.
type Mode uint16

const (
	ModeCursorKeys     Mode = 1
	ModeKeypad         Mode = 66
	ModeCursorVisible  Mode = 25
	ModeFocusEvent     Mode = 1004
	ModeAltScroll      Mode = 1007
	ModeBracketedPaste Mode = 2004
	ModePasteEvents    Mode = 5522
	ModeSyncOutput     Mode = 2026
	ModeGraphemes      Mode = 2027
	ModeColorScheme    Mode = 2031
	ModeInBandResize   Mode = 2048
)

type modeState struct {
	mode Mode
	on   bool
}

func modeLookup(list []modeState, m Mode) (bool, bool) {
	for _, entry := range list {
		if entry.mode == m {
			return entry.on, true
		}
	}
	return false, false
}

func modeSet(list *[]modeState, m Mode, v bool) {
	for i := range *list {
		if (*list)[i].mode == m {
			(*list)[i].on = v
			return
		}
	}
	*list = append(*list, modeState{mode: m, on: v})
}

func (t *Terminal) Mode(m Mode) bool {
	if t == nil || t.core == nil {
		return false
	}
	if v, ok := modeLookup(t.modes, m); ok {
		return v
	}
	if m < 0x8000 {
		return t.core.DECMode(int(m))
	}
	return t.core.ANSIMode(int(m & 0x7fff))
}

func (t *Terminal) SetMode(m Mode, v bool) {
	if t == nil {
		return
	}
	modeSet(&t.modes, m, v)
	t.modeVersion++
}

func (t *Terminal) SetModeDefault(m Mode, v bool) {
	if t == nil {
		return
	}
	modeSet(&t.defaultMode, m, v)
	modeSet(&t.modes, m, v)
	t.modeVersion++
}

func (t *Terminal) MouseTracking() bool {
	return t != nil && t.core != nil && t.core.ModeState().MouseTracking != 0
}

// MouseShape returns the default pointer shape; govt has no OSC 22 state.
func (t *Terminal) MouseShape() int { return 0 }

// TermColors are a terminal's colors.
type TermColors struct {
	Foreground, Background, Cursor          RGB
	HasForeground, HasBackground, HasCursor bool
	Palette                                 [256]RGB
}

func rgbOf(c govt.Color) (RGB, bool) {
	if c.IsDefault() {
		return RGB{}, false
	}
	r, g, b := c.RGB()
	return RGB{r, g, b}, true
}

// Colors returns current colors, or the configured defaults.
func (t *Terminal) Colors(defaults bool) TermColors {
	if t == nil || t.core == nil {
		return TermColors{}
	}
	if defaults {
		return t.defaults
	}
	var out TermColors
	out.Foreground, out.HasForeground = rgbOf(t.core.DefaultForeground())
	out.Background, out.HasBackground = rgbOf(t.core.DefaultBackground())
	out.Cursor, out.HasCursor = rgbOf(t.core.CursorColor())
	for i, c := range t.core.PaletteSnapshot() {
		out.Palette[i], _ = rgbOf(c)
	}
	return out
}

func (t *Terminal) AltScreen() bool {
	return t != nil && t.core != nil && t.core.UsingAltScreen()
}

func (t *Terminal) Scrollbar() Scrollbar {
	if t == nil || t.core == nil {
		return Scrollbar{}
	}
	_, rows := t.core.Size()
	total := t.core.HistoryLen()
	return Scrollbar{Total: uint64(total), Offset: uint64(t.core.TopHistoryRow()), Len: uint64(rows)}
}

func (t *Terminal) AtBottom() bool {
	return t == nil || t.core == nil || t.core.AtBottom()
}

func (t *Terminal) ScrollToTop() {
	if t != nil && t.core != nil {
		t.core.ScrollToRow(0)
	}
}
func (t *Terminal) ScrollToBottom() {
	if t != nil && t.core != nil {
		t.core.ScrollToBottom()
	}
}
func (t *Terminal) ScrollBy(rows int) {
	if t != nil && t.core != nil {
		// This API uses negative values for older output; govt uses positive ones.
		t.core.ScrollBy(-rows)
	}
}
func (t *Terminal) ScrollToRow(row int) {
	if t != nil && t.core != nil {
		t.core.ScrollToRow(max(row, 0))
	}
}

func (t *Terminal) historyRef(row, col int) (GridRef, bool) {
	if t == nil || t.core == nil || row < 0 || row >= t.core.HistoryLen() {
		return GridRef{}, false
	}
	r := t.core.HistoryRowRef(row)
	if col < 0 || col >= len(r.Cells) {
		return GridRef{}, false
	}
	return GridRef{row: row, col: col, revision: t.core.Revision()}, true
}

func (t *Terminal) CellAt(x, y int) (GridRef, bool) {
	if t == nil || t.core == nil {
		return GridRef{}, false
	}
	return t.historyRef(t.core.TopHistoryRow()+y, x)
}

// SetResizePullBack is retained for compatibility. govt controls reflow at
// construction and has no separate pull-back option.
func (t *Terminal) SetResizePullBack(v bool) {}

func (t *Terminal) ScreenCellAt(x, y int) (GridRef, bool) { return t.historyRef(y, x) }

func (t *Terminal) RowText(y int) (text []rune, cols []int) {
	if t == nil || t.core == nil {
		return nil, nil
	}
	return rowRunes(t.core.HistoryRowRef(t.core.TopHistoryRow()+y), nil, nil)
}

func (t *Terminal) ScreenRowText(y int) (text []rune, cols []int) {
	return t.ScreenRowTextInto(y, new(RowTextScratch), nil, nil)
}

// RowTextScratch holds the cell buffer used to decode one history row at a time.
type RowTextScratch struct {
	cells []govt.Cell
}

// ScreenRowTextInto is ScreenRowText reusing text, cols and scratch.cells when
// they have room. The returned slices are valid until the next call that reuses
// the same buffers.
func (t *Terminal) ScreenRowTextInto(y int, scratch *RowTextScratch, text []rune, cols []int) ([]rune, []int) {
	if t == nil || t.core == nil {
		return text[:0], cols[:0]
	}
	view := t.core.AcquireReadView()
	row, cells := view.HistoryRowInto(y, scratch.cells)
	scratch.cells = cells
	text, cols = rowRunes(row, text[:0], cols[:0])
	view.Release()
	return text, cols
}

func rowRunes(row govt.RowView, text []rune, cols []int) ([]rune, []int) {
	for x, c := range row.Cells {
		if c.Cont {
			continue
		}
		if c.Rune == 0 {
			text, cols = append(text, ' '), append(cols, x)
			continue
		}
		text, cols = append(text, c.Rune), append(cols, x)
		for i := 0; i < c.CombiningLen(); i++ {
			text, cols = append(text, c.CombiningAt(i)), append(cols, x)
		}
	}
	return text, cols
}

// RowPrompt describes OSC 133 prompt membership.
type RowPrompt int32

const (
	NoPrompt RowPrompt = iota
	PromptStart
	PromptContinuation
)

// Row returns prompt and wrap metadata. govt exposes only the latest prompt
// marker, so historical prompt rows are unavailable.
func (t *Terminal) Row(y int) (prompt RowPrompt, wrap bool) {
	if t == nil || t.core == nil {
		return NoPrompt, false
	}
	row := t.core.HistoryRowRef(t.core.TopHistoryRow() + y)
	if t.core.PromptMark() == 'A' {
		_, cy := t.Cursor()
		if y == cy {
			prompt = PromptStart
		}
	}
	return prompt, row.Wrapped
}

func (t *Terminal) ScreenRowWraps(y int) bool {
	return t != nil && t.core != nil && t.core.HistoryRowRef(y).Wrapped
}

func (t *Terminal) cell(ref GridRef) (govt.Cell, bool) {
	if t == nil || t.core == nil || ref.row < 0 || ref.row >= t.core.HistoryLen() {
		return govt.Cell{}, false
	}
	row := t.core.HistoryRowRef(ref.row)
	if ref.col < 0 || ref.col >= len(row.Cells) {
		return govt.Cell{}, false
	}
	return row.Cells[ref.col], true
}

func (t *Terminal) CellWide(ref GridRef) Wide {
	c, ok := t.cell(ref)
	if !ok {
		return Narrow
	}
	if c.Cont {
		return SpacerTail
	}
	if c.Wide {
		return WideChar
	}
	return Narrow
}

// CellIsInput is false because govt does not retain per-cell OSC 133 state.
func (t *Terminal) CellIsInput(ref GridRef) bool { return false }

func (t *Terminal) CursorAtPrompt() bool {
	return t != nil && t.core != nil && !t.core.UsingAltScreen() && (t.core.PromptMark() == 'A' || t.core.PromptMark() == 'B')
}

func (t *Terminal) Hyperlink(ref GridRef) string {
	c, ok := t.cell(ref)
	if !ok || c.Link == 0 {
		return ""
	}
	return t.core.HyperlinkURI(c.Link)
}

func selectionPoint(ref GridRef) govtselection.Point {
	return govtselection.Point{Row: ref.row, Col: ref.col}
}

func (t *Terminal) ref(p govtselection.Point) GridRef {
	ref, _ := t.historyRef(p.Row, p.Col)
	return ref
}

func (t *Terminal) SetSelection(s *Selection) {
	if t == nil || t.core == nil {
		return
	}
	if s == nil {
		t.selection, t.rectSelect = nil, nil
		return
	}
	t.selection = govtselection.NewAt(t.core, selectionPoint(s.start))
	t.selection.ExtendAt(t.core, selectionPoint(s.end))
	if s.rectangle {
		copy := *s
		t.rectSelect = &copy
	} else {
		t.rectSelect = nil
	}
}

func (t *Terminal) ExtendSelection(ref GridRef) bool {
	if t == nil || t.core == nil || t.selection == nil {
		return false
	}
	t.selection.ExtendAt(t.core, selectionPoint(ref))
	if t.rectSelect != nil {
		t.rectSelect.end = ref
	}
	return true
}

func (t *Terminal) SelectAll() (Selection, bool) {
	if t == nil || t.core == nil || t.core.HistoryLen() == 0 {
		return Selection{}, false
	}
	last := t.core.HistoryLen() - 1
	start, ok1 := t.historyRef(0, 0)
	end, ok2 := t.historyRef(last, len(t.core.HistoryRowRef(last).Cells)-1)
	return Selection{start: start, end: end}, ok1 && ok2
}

func (t *Terminal) SelectionText() (string, bool) {
	if t == nil || t.core == nil || t.selection == nil {
		return "", false
	}
	if t.rectSelect != nil {
		return rectangleText(t.core, *t.rectSelect), true
	}
	return t.selection.Text(t.core), true
}

func rectangleText(core *govt.Terminal, s Selection) string {
	start, end := s.start, s.end
	if start.row > end.row {
		start.row, end.row = end.row, start.row
	}
	if start.col > end.col {
		start.col, end.col = end.col, start.col
	}
	var lines []string
	for y := start.row; y <= end.row; y++ {
		row := core.HistoryRowRef(y)
		var b strings.Builder
		for x := start.col; x <= end.col && x < len(row.Cells); x++ {
			c := row.Cells[x]
			if c.Cont {
				continue
			}
			if c.Rune == 0 {
				b.WriteByte(' ')
			} else {
				b.WriteRune(c.Rune)
				for i := 0; i < c.CombiningLen(); i++ {
					b.WriteRune(c.CombiningAt(i))
				}
			}
		}
		lines = append(lines, strings.TrimRight(b.String(), " "))
	}
	return strings.Join(lines, "\n")
}

// Text returns all history with soft-wrapped rows joined and trailing spaces
// trimmed.
func (t *Terminal) Text() string {
	if t == nil || t.core == nil {
		return ""
	}
	var buf []byte
	lineStart := 0
	flushLine := func() {
		for len(buf) > lineStart && buf[len(buf)-1] == ' ' {
			buf = buf[:len(buf)-1]
		}
		buf = append(buf, '\n')
		lineStart = len(buf)
	}
	for y := 0; y < t.core.HistoryLen(); y++ {
		// HistoryRowText reads the compressed log directly, without decoding a
		// dense []Cell for every row just to copy its text.
		buf = append(buf, t.core.HistoryRowText(y)...)
		if !t.core.HistoryRowWrapped(y) {
			flushLine()
		}
	}
	if len(buf) > lineStart {
		flushLine()
	}
	for len(buf) > 0 && buf[len(buf)-1] == '\n' {
		buf = buf[:len(buf)-1]
	}
	return string(buf)
}

// VT is unavailable: govt does not serialize full emulator state.
func (t *Terminal) VT() []byte { return nil }

// Compress has no separate compression pass in govt.
func (t *Terminal) Compress() bool { return false }

func (t *Terminal) Activity() uint64 {
	if t == nil || t.core == nil {
		return 0
	}
	return t.core.Revision()
}

func (t *Terminal) CursorInInput() bool {
	return t != nil && t.core != nil && t.core.PromptMark() == 'B' && !t.core.UsingAltScreen()
}
