package app

// Gio window shell for the terminal: it reuses App session state and the local
// terminal engine, and draws and routes input through gioui.org.

import (
	"fmt"
	"image"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	gio "gioui.org/app"
	gfont "gioui.org/font"
	"gioui.org/font/gofont"
	giofontopentype "gioui.org/font/opentype"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	fontapi "github.com/go-text/typesetting/font"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/terminal"
)

// gioFontFaces returns the bundled Go fonts plus one Windows CJK face, one
// symbol face and, when installed, one Hangul face. Go Mono has no Chinese
// glyphs; without a fallback Gio renders a whole CJK run as tofu. Gio's shaper
// requires the fallback face to match the requested weight and style, so
// gioFontFaceVariants mirrors these faces for the missing combinations:
// Windows has no italic CJK face.
//
// Only the first face of the TTC is kept: YaHei's second face (UI) and the
// separate 17 MB bold file would each parse into tens of megabytes of tables,
// and the UI has the same Chinese glyphs as the regular YaHei face.
func gioFontFaces() []gfont.FontFace {
	return gioFontFacesWith(nil)
}

// gioSetGlyphCacheKey lets a face parsed from a shared mmap view use the
// process-wide decoded-glyph ring, keyed by font file (and collection index).
func gioSetGlyphCacheKey(face gfont.FontFace, key string) {
	if setter, ok := face.Face.(interface{ SetGlyphCacheKey(string) }); ok {
		setter.SetGlyphCacheKey(key)
	}
}

// gioFontFacesWith loads the bundled and fallback faces. A nil loader reads
// ordinary heap copies (tests/previews); the production loader shares bounded
// mmap views and records their leases for the shaper.
func gioFontFacesWith(loader *gioFontLoader) []gfont.FontFace {
	out := append([]gfont.FontFace{}, gofont.Collection()...)
	root := os.Getenv("WINDIR")
	if root == "" {
		root = os.Getenv("SystemRoot")
	}
	if root == "" {
		return out
	}
	root = strings.TrimRight(root, `\/`) + "/Fonts/"
	first := func(names ...string) (gfont.FontFace, bool) {
		for _, name := range names {
			data, err := loader.read(root + name)
			if err != nil {
				continue
			}
			faces, err := giofontopentype.ParseCollection(data)
			if err == nil && len(faces) > 0 {
				if loader != nil {
					gioSetGlyphCacheKey(faces[0], root+name+"#0")
				}
				return faces[0], true
			}
			if loader != nil {
				loader.releaseLast()
			}
		}
		return gfont.FontFace{}, false
	}
	var extra []gfont.FontFace
	if f, ok := first("msyh.ttc", "msyh.ttf", "simhei.ttf", "Deng.ttf", "simsun.ttc"); ok {
		extra = append(extra, f)
	}
	if f, ok := first("seguisym.ttf"); ok {
		extra = append(extra, f)
	}
	// Hangul is not in YaHei. NanumGothic (4 MB) is the light fallback when
	// installed; Malgun Gothic is the standard Windows Korean family.
	if f, ok := first("NanumGothic-Regular.ttf", "malgun.ttf"); ok {
		extra = append(extra, f)
	}
	if len(extra) == 0 {
		return out
	}
	return append(out, gioFontFaceVariants(extra)...)
}

// gioFontFacesFor returns the base fallback collection plus the user's chosen
// terminal family. Gio intentionally resolves a typeface only among faces
// loaded into its shaper, so a family found by the settings picker must be
// read from its font file before it affects rendering. ok is false when the
// family is not installed or its file cannot be parsed; callers then stay on
// Go Mono instead of requesting an unknown family (which would fall back to
// the proportional Go Regular face and break the terminal cell grid).
func gioFontFacesFor(family string) ([]gfont.FontFace, []*gioFontLease, bool) {
	loader := new(gioFontLoader)
	faces := gioFontFacesWith(loader)
	family = strings.TrimSpace(family)
	if family == "" || strings.EqualFold(family, "Go Mono") {
		return faces, loader.leases, true
	}
	for _, f := range faces {
		if strings.EqualFold(string(f.Font.Typeface), family) {
			return faces, loader.leases, true
		}
	}
	path := fontFileForFamily(family)
	if path == "" {
		return faces, loader.leases, false
	}
	data, err := loader.read(path)
	if err != nil {
		return faces, loader.leases, false
	}
	parsed, err := giofontopentype.ParseCollection(data)
	if err != nil || len(parsed) == 0 {
		loader.releaseLast()
		return faces, loader.leases, false
	}
	chosenIndex := 0
	chosen := parsed[0]
	for i, f := range parsed {
		if strings.EqualFold(string(f.Font.Typeface), family) {
			chosen = f
			chosenIndex = i
			break
		}
	}
	chosen.Font.Typeface = gfont.Typeface(family)
	if loader != nil {
		gioSetGlyphCacheKey(chosen, fmt.Sprintf("%s#%d", path, chosenIndex))
	}
	return append(faces, gioFontFaceVariants([]gfont.FontFace{chosen})...), loader.leases, true
}

// gioSharedFace makes all style/weight entries cloned from one installed font
// file return the same go-text Face. text.Shaper.Load calls Face() once per
// FontFace and go-text's NewFace allocates an extents table sized by the
// file's glyph count. Eight clones of a CJK, Hangul or Nerd face otherwise
// allocate eight such tables (about 14 MB with the current fallbacks), though
// outlines and cmap are shared. A Shaper is single-goroutine and owns the
// returned face; gioFontFacesFor builds a fresh collection per shaper.
type gioSharedFace struct {
	face func() *fontapi.Face
}

func (f *gioSharedFace) Face() *fontapi.Face { return f.face() }

// gioFontFaceVariants fills in the style/weight combinations a fallback
// typeface does not ship, sharing one go-text face across those entries.
// Windows provides no italic CJK font: an italic CJK glyph is upright, but is
// selected instead of falling through to tofu.
func gioFontFaceVariants(faces []gfont.FontFace) []gfont.FontFace {
	type key struct {
		typeface gfont.Typeface
		style    gfont.Style
		weight   gfont.Weight
	}
	wrapped := make([]gfont.FontFace, len(faces))
	have := make(map[key]bool, len(faces))
	for i, f := range faces {
		have[key{f.Font.Typeface, f.Font.Style, f.Font.Weight}] = true
		f.Face = &gioSharedFace{face: sync.OnceValue(f.Face.Face)}
		wrapped[i] = f
	}
	byWeight := make(map[key]gfont.FontFace, len(wrapped))
	for _, f := range wrapped {
		k := key{f.Font.Typeface, gfont.Regular, f.Font.Weight}
		if _, ok := byWeight[k]; !ok || f.Font.Style == gfont.Regular {
			byWeight[k] = f
		}
	}
	out := append([]gfont.FontFace{}, wrapped...)
	// These are the weights the terminal and the chrome actually request.
	weights := []gfont.Weight{gfont.Normal, gfont.Medium, gfont.SemiBold, gfont.Bold}
	seen := make(map[gfont.Typeface]bool, len(faces))
	for _, f := range wrapped {
		tf := f.Font.Typeface
		if seen[tf] {
			continue
		}
		seen[tf] = true
		for _, style := range []gfont.Style{gfont.Regular, gfont.Italic} {
			for _, weight := range weights {
				k := key{tf, style, weight}
				if have[k] {
					continue
				}
				src, ok := byWeight[key{tf, gfont.Regular, weight}]
				if !ok {
					src = f // this typeface has no face at that weight
				}
				src.Font.Style = style
				src.Font.Weight = weight
				out = append(out, src)
				have[k] = true
			}
		}
	}
	return out
}

type gioState struct {
	a            *App
	w            *gio.Window
	th           *material.Theme
	ops          op.Ops
	keyTag       struct{}
	pointerTag   struct{}
	scrollTag    struct{}
	clipboardTag struct{}
	filters      []event.Filter
	// ime is the Gio text-input/IME state, kept beside the terminal.
	// See gio_ime.go.
	ime gioIMEState

	menuOpen     bool
	menuRadial   bool
	menuSel      int
	menuX, menuY int
	menuRect     image.Rectangle
	menuActions  []menuAction
	menuClicks   []widget.Clickable

	tipText       string
	tipX          int
	wheelAcc      float64
	modalWheelAcc float64

	selection     *terminal.SelectionGesture
	selecting     bool
	mouseDown     pointer.Buttons
	mouseReported pointer.Buttons
	termTop       int
	termLeft      int

	settings                                         *gioSettings
	settingsButton                                   widget.Clickable
	windowMinClick, windowMaxClick, windowCloseClick widget.Clickable
	maximized                                        bool
	emptyNewClick                                    widget.Clickable

	// shutdown runs after the window is destroyed (MCP/profile cleanup + exit).
	shutdown func()

	tabClicks   []widget.Clickable
	closeClicks []widget.Clickable
	addClick    widget.Clickable
	addButton   image.Rectangle // last painted new-tab button, for hit geometry tests

	snap              terminal.ScreenSnapshot
	lastTerm          *terminal.Terminal
	cellW             float32
	cellH             float32
	measuredPx        int
	fontFamily        string
	fontRequested     string
	fontConfig        config.Font
	fontSynced        bool
	fontLeases        []*gioFontLease
	title             string
	lastTheme         *terminal.Theme
	cursorBlinkActive bool

	// wake asks the window for a frame. Terminal output and input changes call
	// it through SetRedraw instead of a permanent 60 Hz frame timer.
	wake       func()
	redrawTerm *terminal.Terminal

	// rowRing is a fixed-size ring of replayable terminal-row Gio ops. Slots
	// are reused by cursor instead of allocated/deleted in a map; an entry's
	// op.Ops address must stay stable because its CallOp points at it.
	iconCache     map[gioIconKey]*gioCachedIcon
	rowRing       []*gioRowCacheEntry
	rowIndex      map[gioRowKey]*gioRowCacheEntry
	rowNext       int
	rowStyle      gioRowStyleKey
	rowStyleValid bool
	rowFrame      uint64
	rowBuilds     uint64
	rowReuses     uint64
}

// gioWindowOptions creates the window without the native title bar: the tab
// strip is the title bar and fills the top of the window like a browser.
func gioWindowOptions() []gio.Option {
	return []gio.Option{
		gio.Title("Germ"),
		gio.Size(unit.Dp(1180), unit.Dp(760)),
		gio.Decorated(false),
	}
}

// RunGio opens the Gio-driven window and blocks until it closes. An optional
// shutdown callback runs on DestroyEvent after the app is closed, because
// gio.Main does not return on Windows.
func (a *App) RunGio(shutdown ...func()) error {
	th := material.NewTheme()
	st := &gioState{a: a, th: th}
	if len(shutdown) > 0 {
		st.shutdown = shutdown[0]
	}
	st.syncGioFonts()
	st.filters = gioKeyFilters(&st.keyTag)
	st.w = new(gio.Window)
	st.wake = st.w.Invalidate
	st.w.Option(gioWindowOptions()...)
	if err := a.open(); err != nil {
		fmt.Fprintf(os.Stderr, "germ: %v\n", err)
	}
	go func() {
		if err := st.loop(); err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
		}
	}()
	gio.Main()
	return nil
}

// syncGioFonts rebuilds the shaper when any terminal font setting changes
// (family, size, italic or spacing). A font-config change invalidates every
// decoded glyph too: ClearGlyphCache starts the shared ring empty and the new
// shaper refills it on demand.
func (st *gioState) syncGioFonts() {
	fontCfg := st.a.config().Font
	if st.fontSynced && fontCfg == st.fontConfig {
		return
	}
	st.fontSynced = true
	st.fontConfig = fontCfg
	req := strings.TrimSpace(fontCfg.Family)
	st.fontRequested = req
	fontapi.ClearGlyphCache()
	faces, leases, ok := gioFontFacesFor(req)
	effective := "Go Mono"
	if ok && req != "" {
		effective = req
		if strings.EqualFold(req, "Go Mono") {
			effective = "Go Mono"
		}
	}
	st.fontFamily = effective
	oldLeases := st.fontLeases
	st.th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	st.fontLeases = leases
	for _, lease := range oldLeases {
		lease.Release()
	}
	st.measuredPx = 0
	st.cellW, st.cellH = 0, 0
	st.invalidateGioRows()
}

// releaseGioFontLeases drops the mappings held by the shaper being replaced.
// The caller replaces st.th.Shaper before anything can render with it again.
func (st *gioState) releaseGioFontLeases() {
	for _, lease := range st.fontLeases {
		lease.Release()
	}
	st.fontLeases = nil
}

func (st *gioState) loop() error {
	for {
		switch e := st.w.Event().(type) {
		case gio.ConfigEvent:
			st.maximized = e.Config.Mode == gio.Maximized
		case gio.DestroyEvent:
			st.a.Close()
			st.releaseGioFontLeases()
			if st.shutdown != nil {
				st.shutdown()
			}
			return e.Err
		case gio.FrameEvent:
			st.frame(e)
		}
	}
}

func (st *gioState) frame(e gio.FrameEvent) {
	gtx := gio.NewContext(&st.ops, e)
	event.Op(gtx.Ops, &st.keyTag)
	event.Op(gtx.Ops, &st.clipboardTag)
	key.InputHintOp{Tag: &st.keyTag, Hint: key.HintText}.Add(gtx.Ops)
	st.handleKeys(gtx)
	st.handlePointers(gtx)
	st.syncGioFonts()
	if st.settings == nil && st.a.wantSettings.Swap(false) {
		st.openGioSettings()
	}
	st.tipText = ""
	st.cursorBlinkActive = false

	// Paint the whole window background first, in the theme's base color.
	paint.Fill(gtx.Ops, st.gioColorsFor().base)
	top := st.tabStrip(gtx)
	// A tab click can move input focus to its Clickable; always hand the
	// keyboard focus back to the terminal unless the settings editors own it.
	if st.settings == nil {
		gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	}
	if st.activeTerminal() == nil {
		st.drawGioEmptyState(gtx, top)
	} else {
		st.drawTerminal(gtx, top)
	}
	if st.tipText != "" && st.settings == nil && !st.menuOpen {
		st.drawTooltip(gtx, top)
	}
	if st.settings != nil {
		st.drawGioSettings(gtx)
	} else {
		st.drawMenu(gtx)
	}

	for {
		select {
		case text := <-st.a.clipCh:
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
			continue
		default:
		}
		break
	}

	if st.cursorBlinkActive {
		// Cursor blink is the one terminal animation that changes without a
		// terminal event. Wake only at the next 530 ms phase boundary.
		const blinkPhase = 530 * time.Millisecond
		next := e.Now.Truncate(blinkPhase).Add(blinkPhase)
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	title := st.windowTitle()
	if st.w != nil && title != st.title {
		st.title = title
		st.w.Option(gio.Title(title))
	}
	e.Frame(gtx.Ops)
}

// handlePointers turns a secondary-button press in the terminal area into the
// Gio context menu.
func (st *gioState) handlePointers(gtx layout.Context) {
	// The pass-through scroll catcher exists only while a modal surface is
	// open. It wins the wheel before the modal's clickables can block it.
	// Important: do not ask for scroll events when no modal exists. Gio then
	// routes every wheel event here and applyGioWheel drops it because there
	// is no settings page, instead of the terminal pointer handler seeing it.
	if st.settings != nil {
		for {
			ev, ok := gtx.Event(pointer.Filter{
				Target:  &st.scrollTag,
				Kinds:   pointer.Scroll,
				ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
				ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok {
				st.applyGioWheel(gtx, pe.Scroll.Y)
			}
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &st.pointerTag,
			Kinds:  pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Cancel | pointer.Scroll,
			// A zero ScrollRange clamps every wheel delta to zero.
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pt := image.Pt(int(pe.Position.X), int(pe.Position.Y))
		switch pe.Kind {
		case pointer.Scroll:
			// With a modal open the wheel arrives through scrollTag instead.
			if st.settings != nil {
				continue
			}
			if st.menuOpen {
				continue
			}
			if term := st.activeTerminal(); term != nil {
				if term.MouseCaptured() {
					st.gioWheelMouse(gtx, pe)
					continue
				}
				if n := st.gioWheelLines(gtx, float64(pe.Scroll.Y)); n != 0 {
					term.ScrollByLines(n)
				}
			}
		case pointer.Press:
			newly := pe.Buttons &^ st.mouseDown
			st.mouseDown = pe.Buttons
			if st.settings != nil {
				continue
			}
			if st.menuOpen {
				if st.menuRadial {
					st.pressGioRadialMenu(gtx, pt)
				} else if !pt.In(st.menuRect) {
					st.menuOpen = false
				}
				continue
			}
			for _, m := range gioMouseButtons {
				if newly.Contain(m.bit) {
					st.gioMousePress(gtx, pe, m.bit, m.button)
				}
			}
		case pointer.Move, pointer.Drag:
			if st.menuOpen && st.menuRadial {
				st.hoverGioRadialMenu(gtx, pt)
				continue
			}
			if st.selecting {
				st.dragSelection(pe.Position.X-float32(st.termLeft), pe.Position.Y-float32(st.termTop))
			}
			if term := st.activeTerminal(); term != nil && term.MouseCaptured() && pe.Modifiers&key.ModShift == 0 {
				st.gioSendMouse(terminal.MouseMotion, st.gioMotionButton(), pe, st.mouseReported != 0)
			}
		case pointer.Release:
			prev := st.mouseDown
			st.mouseDown = pe.Buttons
			if st.selecting {
				st.endSelection(pe.Position.X-float32(st.termLeft), pe.Position.Y-float32(st.termTop), true)
				if st.a.config().CopyOnSelect {
					st.copyGioSelection(gtx)
				}
			}
			st.gioReleaseMouse(pe, prev&^pe.Buttons)
		case pointer.Cancel:
			st.mouseDown = 0
			if st.selecting {
				st.endSelection(pe.Position.X-float32(st.termLeft), pe.Position.Y-float32(st.termTop), false)
			}
			reported := st.mouseReported
			st.mouseReported = 0
			for _, m := range gioMouseButtons {
				if reported.Contain(m.bit) {
					st.gioSendMouse(terminal.MouseRelease, m.button, pe, false)
				}
			}
		}
	}
}

// gioMouseButtons maps Gio's point buttons to terminal mouse buttons.
var gioMouseButtons = [...]struct {
	bit    pointer.Buttons
	button terminal.MouseButton
}{
	{pointer.ButtonPrimary, terminal.MouseButtonLeft},
	{pointer.ButtonSecondary, terminal.MouseButtonRight},
	{pointer.ButtonTertiary, terminal.MouseButtonMiddle},
	{pointer.ButtonQuaternary, terminal.MouseButtonBack},
	{pointer.ButtonQuinary, terminal.MouseButtonForward},
}

func gioMouseMods(m key.Modifiers) terminal.MouseMods {
	return terminal.MouseMods{
		Shift: m&key.ModShift != 0,
		Ctrl:  m&key.ModCtrl != 0,
		Alt:   m&key.ModAlt != 0,
		Super: m&key.ModSuper != 0,
	}
}

// gioSendMouse reports one event at the terminal cell grid position. The
// terminal's SendMouse applies its live mouse modes and protocol.
func (st *gioState) gioSendMouse(action terminal.MouseAction, button terminal.MouseButton, pe pointer.Event, pressed bool) {
	term := st.activeTerminal()
	if term == nil || st.cellW <= 0 || st.cellH <= 0 || st.snap.Cols < 1 || st.snap.Rows < 1 {
		return
	}
	x := pe.Position.X - float32(st.termLeft)
	y := pe.Position.Y - float32(st.termTop)
	col, row, ok := st.selectionCell(x, y)
	if !ok {
		return
	}
	term.SendMouse(action, button, gioMouseMods(pe.Modifiers), col, row, x, y, st.snap.Cols, st.snap.Rows, int(st.cellW), int(st.cellH), pressed)
}

func (st *gioState) gioMotionButton() terminal.MouseButton {
	for _, m := range gioMouseButtons {
		if st.mouseReported.Contain(m.bit) {
			return m.button
		}
	}
	return terminal.MouseButtonNone
}

func (st *gioState) gioReleaseMouse(pe pointer.Event, released pointer.Buttons) {
	for _, m := range gioMouseButtons {
		if !released.Contain(m.bit) || !st.mouseReported.Contain(m.bit) {
			continue
		}
		st.mouseReported &^= m.bit
		st.gioSendMouse(terminal.MouseRelease, m.button, pe, st.mouseReported != 0)
	}
}

// gioMousePress routes a press: a program that captures the mouse gets all
// buttons (Shift still selects text); otherwise left selects, the configured
// right-click action runs, middle-click paste is honoured, and the remaining
// buttons are ignored.
func (st *gioState) gioMousePress(gtx layout.Context, pe pointer.Event, bit pointer.Buttons, button terminal.MouseButton) {
	term := st.activeTerminal()
	captured := term != nil && term.MouseCaptured()
	shift := pe.Modifiers&key.ModShift != 0
	report := captured && !shift
	switch bit {
	case pointer.ButtonPrimary:
		if report {
			st.mouseReported |= bit
			st.gioSendMouse(terminal.MousePress, button, pe, true)
			term.ClearSelection()
			return
		}
		st.beginSelection(pe.Position.X-float32(st.termLeft), pe.Position.Y-float32(st.termTop), shift)
	case pointer.ButtonSecondary:
		if report {
			st.mouseReported |= bit
			st.gioSendMouse(terminal.MousePress, button, pe, true)
			return
		}
		st.gioRightClick(gtx, pe)
	case pointer.ButtonTertiary:
		if st.a.config().MiddleClick != "ignore" {
			gtx.Execute(clipboard.ReadCmd{Tag: &st.clipboardTag})
			return
		}
		if report {
			st.mouseReported |= bit
			st.gioSendMouse(terminal.MousePress, button, pe, true)
		}
	default:
		if report {
			st.mouseReported |= bit
			st.gioSendMouse(terminal.MousePress, button, pe, true)
		}
	}
}

// gioRightClick applies the configured uncaptured right-click action. A
// capturing program receives the button before this is reached; Shift also
// asks for this action instead of the program (see gioMousePress).
func (st *gioState) gioRightClick(gtx layout.Context, pe pointer.Event) {
	switch st.a.config().RightClick {
	case "paste":
		gtx.Execute(clipboard.ReadCmd{Tag: &st.clipboardTag})
	case "copy":
		st.copyGioSelection(gtx)
	case "copy-or-paste":
		if term := st.activeTerminal(); term != nil && term.SelectedText() != "" {
			st.copyGioSelection(gtx)
		} else {
			gtx.Execute(clipboard.ReadCmd{Tag: &st.clipboardTag})
		}
	case "ignore":
	default:
		st.menuX, st.menuY = int(pe.Position.X), int(pe.Position.Y)
		st.openGioMenu()
	}
}

// gioWheelMouse sends wheel button reports to a mouse-capturing program.
// Gio's positive Scroll.Y is wheel-down; gioWheelLines therefore returns a
// negative row count for wheel-down.
func (st *gioState) gioWheelMouse(gtx layout.Context, pe pointer.Event) {
	n := st.gioWheelLines(gtx, float64(pe.Scroll.Y))
	if n == 0 {
		return
	}
	button := terminal.MouseWheelUp
	if n < 0 {
		button = terminal.MouseWheelDown
		n = -n
	}
	for range n {
		st.gioSendMouse(terminal.MousePress, button, pe, st.mouseReported != 0)
	}
}

func (st *gioState) selectionCell(x, y float32) (int, int, bool) {
	if st.snap.Cols < 1 || st.snap.Rows < 1 || st.cellW <= 0 || st.cellH <= 0 {
		return 0, 0, false
	}
	col := int(x / st.cellW)
	row := int(y / st.cellH)
	if col < 0 {
		col = 0
	}
	if col >= st.snap.Cols {
		col = st.snap.Cols - 1
	}
	if row < 0 {
		row = 0
	}
	if row >= st.snap.Rows {
		row = st.snap.Rows - 1
	}
	return col, row, true
}

func (st *gioState) beginSelection(x, y float32, shift bool) {
	if st.selection == nil {
		g, err := terminal.NewSelectionGesture()
		if err != nil {
			return
		}
		st.selection = g
	}
	term := st.activeTerminal()
	if term == nil {
		return
	}
	col, row, ok := st.selectionCell(x, y)
	if !ok {
		return
	}
	st.selection.Press(term, col, row, float64(x), float64(y), shift)
	st.selecting = true
}

func (st *gioState) dragSelection(x, y float32) {
	term := st.activeTerminal()
	if term == nil || st.selection == nil {
		return
	}
	col, row, ok := st.selectionCell(x, y)
	if !ok {
		return
	}
	st.selection.Drag(term, col, row, float64(x), float64(y), st.snap.Cols, st.snap.Rows, int(st.cellW), int(st.cellH))
}

func (st *gioState) endSelection(x, y float32, valid bool) {
	term := st.activeTerminal()
	if term != nil && st.selection != nil {
		col, row, ok := st.selectionCell(x, y)
		if valid && ok {
			st.selection.Release(term, col, row, true)
		} else {
			st.selection.Release(term, 0, 0, false)
		}
	}
	st.selecting = false
}

func (st *gioState) openGioMenu() {
	a := st.a
	a.mu.Lock()
	var tb *tab
	if a.active >= 0 && a.active < len(a.tabs) {
		tb = a.tabs[a.active]
	}
	a.mu.Unlock()
	all := a.menuActions(tb)
	actions := configuredMenuActions(all, a.config().MenuItems)
	if len(actions) == 0 {
		actions = all
	}
	if len(actions) == 0 {
		st.menuOpen = false
		return
	}
	st.menuActions = actions
	st.menuClicks = make([]widget.Clickable, len(actions))
	st.menuRadial = a.config().MenuStyle == "radial"
	if st.menuRadial {
		st.menuSel = radialFocusClose
	} else {
		st.menuSel = -1
	}
	st.menuOpen = true
}

func (st *gioState) copyGioSelection(gtx layout.Context) {
	term := st.activeTerminal()
	if term == nil {
		return
	}
	text := term.SelectedText()
	if text == "" {
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

func (st *gioState) windowTitle() string {
	views, active := st.a.snapshot()
	if active >= 0 && active < len(views) {
		return "Germ — " + views[active].label(active)
	}
	return "Germ"
}

func (st *gioState) activeTerminal() *terminal.Terminal {
	st.a.mu.Lock()
	defer st.a.mu.Unlock()
	if st.a.active < 0 || st.a.active >= len(st.a.tabs) {
		return nil
	}
	t, _ := st.a.tabs[st.a.active].term.(*terminal.Terminal)
	return t
}

func (st *gioState) handleKeys(gtx layout.Context) {
	var term *terminal.Terminal
	if !st.imeTextActive() {
		// A settings editor or menu owns the text input while it is open.
		// Drop the terminal's IME shadow so it cannot leak into the dialog,
		// then start fresh when the terminal gets focus back.
		st.ime = gioIMEState{}
	}
	filters := make([]event.Filter, 0, len(st.filters)+1)
	filters = append(filters, key.FocusFilter{Target: &st.keyTag})
	filters = append(filters, st.filters...)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		// A shortcut earlier in this same batch may have switched or closed the
		// tab, so resolve the active terminal per event, never a stale one.
		term = st.activeTerminal()
		switch e := ev.(type) {
		case key.FocusEvent:
			// Gio clears the router's editor state whenever focus moves.
			// Mirror that reset; the next syncGioIME advertises the same.
			st.flushIMEText(term)
			st.ime = gioIMEState{}
			continue
		case key.SelectionEvent:
			st.ime.sel = key.Range(e)
			continue
		case key.SnippetEvent:
			continue
		case key.CompositionEvent:
			if st.imeTextActive() {
				st.imeComposition(term, e)
			}
			continue
		case key.EditEvent:
			if st.imeTextActive() {
				st.imeEdit(term, e)
			}
			continue
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if st.settings != nil {
			if p := st.settings.picker; p != nil {
				if ke.Name == key.NameEscape || (ke.Modifiers&key.ModCtrl != 0 && string(ke.Name) == ",") {
					st.settings.picker = nil
				}
				continue
			}
			if ke.Name == key.NameEscape || (ke.Modifiers&key.ModCtrl != 0 && string(ke.Name) == ",") {
				st.settings = nil
				continue
			}
			if ke.Name == key.NamePageDown || ke.Name == key.NamePageUp {
				d := gtx.Dp(unit.Dp(360))
				if ke.Name == key.NamePageUp {
					d = -d
				}
				st.settings.scroll += d
			}
			continue
		}
		if st.menuOpen {
			if st.menuRadial {
				st.gioRadialKey(string(ke.Name), ke.Modifiers&key.ModShift != 0, gtx)
				continue
			}
			switch ke.Name {
			case key.NameEscape:
				st.menuOpen = false
			case key.NameDownArrow:
				st.moveGioMenu(1)
			case key.NameUpArrow:
				st.moveGioMenu(-1)
			case key.NameReturn, key.NameEnter:
				st.chooseGioMenuSelection(gtx)
			}
			continue
		}
		if st.handleShortcut(gtx, ke) {
			continue
		}
		if term == nil {
			continue
		}
		// Printable keys already produced a key.EditEvent carrying the
		// character (including shifted '@'). Sending the matching key.Event
		// too would type every such character twice; keep key.Events for
		// named keys and for modifier shortcuts only.
		if gioKeyTypesText(ke) {
			continue
		}
		if name := gioKeyName(ke); name != "" {
			term.SendKey(name)
		}
	}
	st.flushIMEText(term)
	if st.imeTextActive() {
		st.syncGioIME(gtx)
	}

	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &st.clipboardTag, Type: "application/text"})
		if !ok {
			break
		}
		if de, ok := ev.(transfer.DataEvent); ok {
			if rc := de.Open(); rc != nil {
				data, _ := io.ReadAll(io.LimitReader(rc, 8<<20))
				rc.Close()
				if t := st.activeTerminal(); t != nil {
					t.Paste(string(data))
				}
			}
		}
	}
}

func (st *gioState) handleShortcut(gtx layout.Context, e key.Event) bool {
	if e.Modifiers&key.ModCtrl == 0 {
		return false
	}
	shift := e.Modifiers&key.ModShift != 0
	name := strings.ToLower(string(e.Name))
	switch {
	case shift && name == "t":
		st.a.Open()
		return true
	case shift && name == "w":
		st.a.CloseActive()
		return true
	case shift && name == "c":
		st.copyGioSelection(gtx)
		return true
	case shift && name == "v":
		gtx.Execute(clipboard.ReadCmd{Tag: &st.clipboardTag})
		return true
	case name == strings.ToLower(string(key.NameTab)):
		if shift {
			st.a.Cycle(-1)
		} else {
			st.a.Cycle(1)
		}
		return true
	case !shift && len(name) == 1 && name[0] >= '1' && name[0] <= '9':
		st.a.Activate(int(name[0] - '1'))
		return true
	case !shift && name == ",":
		st.openGioSettings()
		return true
	}
	return false
}

func gioKeyName(e key.Event) string {
	n := string(e.Name)
	var base string
	switch e.Name {
	case key.NameReturn, key.NameEnter:
		base = "enter"
	case key.NameEscape:
		base = "escape"
	case key.NameTab:
		base = "tab"
	case key.NameSpace:
		base = "space"
	case key.NameDeleteBackward:
		base = "backspace"
	case key.NameDeleteForward:
		base = "delete"
	case key.NameLeftArrow:
		base = "left"
	case key.NameRightArrow:
		base = "right"
	case key.NameUpArrow:
		base = "up"
	case key.NameDownArrow:
		base = "down"
	case key.NameHome:
		base = "home"
	case key.NameEnd:
		base = "end"
	case key.NamePageUp:
		base = "pageup"
	case key.NamePageDown:
		base = "pagedown"
	default:
		switch {
		case len(n) == 1:
			base = strings.ToLower(n)
		case len(n) >= 2 && n[0] == 'F':
			// Function keys arrive as F1..F12; terminal/keys.go understands them.
			base = strings.ToLower(n)
		default:
			return ""
		}
	}
	var mods []string
	if e.Modifiers&key.ModCtrl != 0 {
		mods = append(mods, "ctrl")
	}
	if e.Modifiers&key.ModShift != 0 {
		mods = append(mods, "shift")
	}
	if e.Modifiers&key.ModAlt != 0 {
		mods = append(mods, "alt")
	}
	if e.Modifiers&key.ModSuper != 0 {
		mods = append(mods, "super")
	}
	if len(mods) > 0 {
		return strings.Join(mods, "+") + "+" + base
	}
	return base
}

func gioKeyFilters(tag event.Tag) []event.Filter {
	// key.Filter treats Optional as the complete set of allowed modifiers; a
	// zero Optional rejects every Ctrl/Shift shortcut. Allow all modifiers
	// here and let handleShortcut decide what to do.
	anyMod := key.ModCtrl | key.ModCommand | key.ModShift | key.ModAlt | key.ModSuper
	return []event.Filter{
		key.Filter{Name: key.NameEscape, Optional: anyMod},
		key.Filter{Name: ",", Required: key.ModCtrl, Optional: anyMod},
		key.Filter{Focus: tag, Name: key.NameTab, Optional: anyMod},
		key.Filter{Focus: tag, Name: key.NameReturn, Optional: anyMod},
		key.Filter{Focus: tag, Name: key.NameEnter, Optional: anyMod},
		key.Filter{Focus: tag, Name: key.NameSpace, Optional: anyMod},
		key.Filter{Focus: tag, Optional: anyMod},
	}
}

// drawTooltip places the hovered icon's caption just below the tab bar,
// centred under its button and kept inside the window.
func (st *gioState) drawTooltip(gtx layout.Context, top int) {
	t := st.gioColorsFor()
	if st.tipText == "" {
		return
	}
	sz := gioMeasureText(gtx, st.th, 11, gfont.Normal, st.tipText, 1<<20, 1)
	w := sz.X + 20
	x := st.tipX - w/2
	if x < 6 {
		x = 6
	}
	if x+w > gtx.Constraints.Max.X-6 {
		x = gtx.Constraints.Max.X - 6 - w
	}
	gioTooltip(gtx, st.th, t, st.tipText, image.Pt(x, top+6))
}

// gioWheelLines turns Gio's pixel scroll delta into whole terminal rows.
// Positive rows go toward older output, which is how Terminal.ScrollByLines
// is defined. Gio reports a positive Scroll.Y for a wheel-down notch, so the
// sign is flipped here; WheelDirection=inverted flips it back and WheelSpeed
// scales the amount. Fractional deltas accumulate across events.
func (st *gioState) gioWheelLines(gtx layout.Context, scrollY float64) int {
	cfg := st.a.config()
	unit := float64(gtx.Dp(unit.Dp(33)))
	if unit <= 0 {
		unit = 33
	}
	lines := -scrollY * wheelSpeed(cfg.WheelSpeed) / unit
	if wheelInvert(cfg.WheelDirection) {
		lines = -lines
	}
	st.wheelAcc += lines
	n := int(st.wheelAcc)
	st.wheelAcc -= float64(n)
	return n
}
