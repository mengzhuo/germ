package app

// Gio window shell for the terminal. This file is the beginning of the
// replacement for the nsgo window path: it reuses App session state and
// terminal.Terminal, but draws and routes input through gioui.org.

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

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
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	"github.com/nsgo-dev/nsgo/base/terminal"
)

// gioFontFaces is the bundled Go fonts plus a Windows CJK face. Go Mono has no
// Chinese glyphs; without a fallback Gio renders the whole CJK run as tofu.
func gioFontFaces() []gfont.FontFace {
	base := gofont.Collection()
	out := append([]gfont.FontFace{}, base...)
	root := os.Getenv("WINDIR")
	if root == "" {
		root = os.Getenv("SystemRoot")
	}
	if root == "" {
		return out
	}
	for _, name := range []string{"msyh.ttc", "msyh.ttf", "simhei.ttf", "Deng.ttf"} {
		data, err := os.ReadFile(root + "/Fonts/" + name)
		if err != nil {
			continue
		}
		faces, err := giofontopentype.ParseCollection(data)
		if err == nil && len(faces) > 0 {
			return append(out, faces...)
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
	clipboardTag struct{}
	filters      []event.Filter

	menuOpen     bool
	menuX, menuY int
	menuRect     image.Rectangle
	menuActions  []menuAction
	menuClicks   []widget.Clickable

	selection *terminal.SelectionGesture
	selecting bool
	termTop   int

	settings       *gioSettings
	settingsButton widget.Clickable

	tabClicks   []widget.Clickable
	closeClicks []widget.Clickable
	addClick    widget.Clickable

	snap       terminal.ScreenSnapshot
	lastTerm   *terminal.Terminal
	cellW      float32
	cellH      float32
	measuredPx int
	title      string
	lastTheme  *terminal.Theme
}

// RunGio opens the Gio-driven window and blocks until it closes.
func (a *App) RunGio() error {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gioFontFaces()))
	st := &gioState{a: a, th: th}
	st.filters = gioKeyFilters(&st.keyTag)
	st.w = new(gio.Window)
	st.w.Option(gio.Title("Germ"), gio.Size(unit.Dp(1180), unit.Dp(760)))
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

func (st *gioState) loop() error {
	for {
		switch e := st.w.Event().(type) {
		case gio.DestroyEvent:
			st.a.Close()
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
	st.handleKeys(gtx)
	st.handlePointers(gtx)

	// Paint the whole window background first.
	paint.Fill(gtx.Ops, color.NRGBA{R: 18, G: 22, B: 28, A: 255})
	top := st.tabStrip(gtx)
	// A tab click can move input focus to its Clickable; always hand the
	// keyboard focus back to the terminal unless the settings editors own it.
	if st.settings == nil {
		gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	}
	st.drawTerminal(gtx, top)
	if st.settings != nil {
		st.drawGioSettings(gtx)
	} else {
		st.drawMenu(gtx)
	}

	cr := st.a.config()
	rate := cr.RedrawRate
	if rate < 1 {
		rate = 10
	}
	gtx.Execute(op.InvalidateCmd{At: e.Now.Add(time.Second / time.Duration(rate))})
	title := st.windowTitle()
	if title != st.title {
		st.title = title
		st.w.Option(gio.Title(title))
	}
	e.Frame(gtx.Ops)
}

// handlePointers turns a secondary-button press in the terminal area into the
// first Gio context-menu slice. The old radial presentation is still nsgo-only.
func (st *gioState) handlePointers(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &st.pointerTag,
			Kinds:  pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Cancel | pointer.Scroll,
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
			if st.settings != nil {
				st.settings.scroll -= int(pe.Scroll.Y) * gtx.Dp(unit.Dp(48))
				continue
			}
			if st.menuOpen {
				continue
			}
			if term := st.activeTerminal(); term != nil {
				n := int(pe.Scroll.Y)
				if n == 0 && pe.Scroll.Y != 0 {
					n = 1
					if pe.Scroll.Y < 0 {
						n = -1
					}
				}
				term.ScrollByLines(n)
			}
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonSecondary) {
				if st.settings != nil {
					continue
				}
				st.openGioMenu()
				st.menuX, st.menuY = pt.X, pt.Y
				continue
			}
			if st.settings != nil {
				continue
			}
			if st.menuOpen {
				if !pt.In(st.menuRect) {
					st.menuOpen = false
				}
				continue
			}
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				st.beginSelection(pe.Position.X, pe.Position.Y-float32(st.termTop), pe.Modifiers&key.ModShift != 0)
			}
		case pointer.Move, pointer.Drag:
			if st.selecting {
				st.dragSelection(pe.Position.X, pe.Position.Y-float32(st.termTop))
			}
		case pointer.Release, pointer.Cancel:
			if st.selecting {
				st.endSelection(pe.Position.X, pe.Position.Y-float32(st.termTop), pe.Kind == pointer.Release)
				if pe.Kind == pointer.Release && st.a.config().CopyOnSelect {
					st.copyGioSelection(gtx)
				}
			}
		}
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
	st.menuOpen = true
}

// drawMenu paints the list context menu in Gio. It is deliberately a list
// first: the radial menu has its own geometry state machine in menu_radial.go.
func (st *gioState) drawMenu(gtx layout.Context) {
	if !st.menuOpen || len(st.menuActions) == 0 {
		return
	}
	pad := gtx.Dp(unit.Dp(5))
	itemH := gtx.Dp(unit.Dp(30))
	w := gtx.Dp(unit.Dp(250))
	h := pad*2 + itemH*len(st.menuActions)
	x, y := st.menuX, st.menuY
	if x+w > gtx.Constraints.Max.X {
		x = gtx.Constraints.Max.X - w
	}
	if y+h > gtx.Constraints.Max.Y {
		y = gtx.Constraints.Max.Y - h
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	st.menuRect = image.Rect(x, y, x+w, y+h)
	rr := clip.UniformRRect(image.Rect(x, y, x+w, y+h), gtx.Dp(unit.Dp(8))).Push(gtx.Ops)
	paint.Fill(gtx.Ops, color.NRGBA{R: 29, G: 35, B: 45, A: 255})
	rr.Pop()
	paint.FillShape(gtx.Ops, color.NRGBA{R: 62, G: 73, B: 90, A: 255}, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+1)}.Op())

	chosen := -1
	for i := range st.menuActions {
		i := i
		act := st.menuActions[i]
		disabled := act.disabled != nil && act.disabled()
		if t := st.activeTerminal(); t != nil {
			switch act.id {
			case "copy":
				disabled = t.SelectedText() == ""
			case "paste", "select-all", "clear":
				disabled = false
			}
		}
		ig := gtx
		ig.Constraints = layout.Constraints{Min: image.Pt(w-2*pad, itemH), Max: image.Pt(w-2*pad, itemH)}
		off := op.Offset(image.Pt(x+pad, y+pad+i*itemH)).Push(gtx.Ops)
		clicked := st.menuClicks[i].Clicked(ig)
		if clicked && !disabled {
			chosen = i
		}
		colorText := color.NRGBA{R: 234, G: 239, B: 249, A: 255}
		if disabled {
			colorText = color.NRGBA{R: 103, G: 113, B: 130, A: 255}
		}
		st.menuClicks[i].Layout(ig, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Label(st.th, unit.Sp(13), act.text)
					lbl.Color = colorText
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if act.shortcut == "" {
						return layout.Dimensions{}
					}
					lbl := material.Label(st.th, unit.Sp(11), act.shortcut)
					lbl.Color = color.NRGBA{R: 125, G: 137, B: 157, A: 255}
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
			)
		})
		off.Pop()
	}
	if chosen >= 0 {
		act := st.menuActions[chosen]
		st.menuOpen = false
		st.menuActions = nil
		st.menuClicks = nil
		term := st.activeTerminal()
		switch act.id {
		case "settings":
			st.openGioSettings()
		case "copy":
			st.copyGioSelection(gtx)
		case "paste":
			gtx.Execute(clipboard.ReadCmd{Tag: &st.clipboardTag})
		case "select-all":
			if term != nil {
				term.SelectAllText()
			}
		case "clear":
			if term != nil {
				term.ClearScreen()
			}
		default:
			act.run()
		}
	}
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

const gioTabBarHeight = 40

func gioTabWidth(label string) int {
	n := len([]rune(label))
	w := 24 + n*8 + 24
	if w < 68 {
		w = 68
	}
	if w > 220 {
		w = 220
	}
	return w
}

func (st *gioState) tabStrip(gtx layout.Context) int {
	views, active := st.a.snapshot()
	for len(st.tabClicks) < len(views) {
		st.tabClicks = append(st.tabClicks, widget.Clickable{})
	}
	for len(st.closeClicks) < len(views) {
		st.closeClicks = append(st.closeClicks, widget.Clickable{})
	}
	barH := gtx.Dp(unit.Dp(gioTabBarHeight))
	width := gtx.Constraints.Max.X
	// Chrome-like bar background plus a one-pixel bottom rule.
	paint.FillShape(gtx.Ops, color.NRGBA{R: 18, G: 22, B: 28, A: 255}, clip.Rect{Max: image.Pt(width, barH)}.Op())
	paint.FillShape(gtx.Ops, color.NRGBA{R: 38, G: 45, B: 58, A: 255}, clip.Rect{Min: image.Pt(0, barH-1), Max: image.Pt(width, barH)}.Op())

	gtx.Constraints = layout.Constraints{Max: image.Pt(width, barH)}
	var children []layout.FlexChild
	clickedTab, clickedClose := -1, -1
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(8, 0)}
	}))
	for i := range views {
		i := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return st.tabButton(gtx, views[i], i, i == active, &clickedTab, &clickedClose)
		}))
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(4, 0)}
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return st.tabPlus(gtx)
	}))
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, 0)}
	}))
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		clicked := st.settingsButton.Clicked(gtx)
		lbl := material.Label(st.th, unit.Sp(13), "Settings")
		lbl.Color = color.NRGBA{R: 170, G: 180, B: 200, A: 255}
		d := st.settingsButton.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return lbl.Layout(gtx) })
		if clicked {
			st.openGioSettings()
		}
		return d
	}))
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(8, 0)} }))
	layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	if clickedClose >= 0 {
		_ = st.a.closeAt(clickedClose)
	} else if clickedTab >= 0 {
		st.a.Activate(clickedTab)
	}
	return barH
}

func (st *gioState) tabButton(gtx layout.Context, tv tabView, index int, active bool, clickedTab, clickedClose *int) layout.Dimensions {
	w := gioTabWidth(tv.label(index))
	h := gtx.Dp(unit.Dp(32))
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, h), Max: image.Pt(w, h)}
	if active {
		rr := clip.UniformRRect(image.Rect(0, 0, w, h), gtx.Dp(unit.Dp(7))).Push(gtx.Ops)
		paint.Fill(gtx.Ops, color.NRGBA{R: 32, G: 38, B: 50, A: 255})
		rr.Pop()
	}
	textColor := color.NRGBA{R: 148, G: 158, B: 176, A: 255}
	if active {
		textColor = color.NRGBA{R: 242, G: 246, B: 253, A: 255}
	}
	click := &st.tabClicks[index]
	closeClick := &st.closeClicks[index]
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = h
			if click.Clicked(gtx) {
				*clickedTab = index
			}
			d := click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(st.th, unit.Sp(12), tv.label(index))
				lbl.Color = textColor
				lbl.MaxLines = 1
				lbl.Truncator = "…"
				return lbl.Layout(gtx)
			})
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s := gtx.Dp(unit.Dp(24))
			gtx.Constraints = layout.Constraints{Min: image.Pt(s, s), Max: image.Pt(s+2, s)}
			if closeClick.Clicked(gtx) {
				*clickedClose = index
			}
			d := closeClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(st.th, unit.Sp(15), "×")
				lbl.Color = textColor
				return lbl.Layout(gtx)
			})
			return d
		}),
	)
	return dims
}

func (st *gioState) tabPlus(gtx layout.Context) layout.Dimensions {
	s := gtx.Dp(unit.Dp(28))
	gtx.Constraints = layout.Constraints{Min: image.Pt(s, s), Max: image.Pt(s, s)}
	clicked := st.addClick.Clicked(gtx)
	d := st.addClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(st.th, unit.Sp(19), "+")
		lbl.Color = color.NRGBA{R: 170, G: 180, B: 200, A: 255}
		return lbl.Layout(gtx)
	})
	if clicked {
		st.a.Open()
	}
	return d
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

func screenColor(c terminal.ScreenColor) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
}

func (st *gioState) measureCell(shaper *text.Shaper, face gfont.Font, px int) (float32, float32) {
	if px < 1 {
		px = 13
	}
	shaper.LayoutString(text.Parameters{Font: face, PxPerEm: fixed.I(px), MaxLines: 1}, "M")
	var advance float32
	for {
		g, ok := shaper.NextGlyph()
		if !ok {
			break
		}
		advance += float32(g.Advance) / 64
	}
	if advance <= 0 {
		advance = float32(px) * 0.6
	}
	line := float32(px) * 1.4
	if line < 1 {
		line = 1
	}
	return advance, line
}

func (st *gioState) drawTerminal(gtx layout.Context, top int) {
	term := st.activeTerminal()
	if term == nil {
		return
	}
	cfg := st.a.config()
	// Apply the configured light/dark theme through the same terminal path
	// the old View used, before Snapshot reads its resolved colors.
	th := st.a.darkTheme
	if cfg.Appearance == "light" {
		th = st.a.lightTheme
	}
	if th != nil && th != st.lastTheme {
		term.ApplyTheme(th)
		st.lastTheme = th
	}
	if err := term.Snapshot(&st.snap); err != nil {
		return
	}
	st.termTop = top
	fontSize := cfg.Font.Size
	if fontSize <= 0 {
		fontSize = 13
	}
	px := gtx.Sp(unit.Sp(float32(fontSize)))
	// Gio's system font scan did not resolve a usable terminal face here; Go Mono
	// comes from the bundled Go font collection and is a real fixed-pitch face.
	face := gfont.Font{Typeface: "Go Mono"}
	if st.measuredPx != px || st.lastTerm != nil && st.cellW == 0 {
		st.cellW, st.cellH = st.measureCell(st.th.Shaper, face, px)
		st.measuredPx = px
	}
	if st.cellW <= 0 {
		return
	}
	area := image.Rectangle{Min: image.Pt(0, top), Max: gtx.Constraints.Max}
	areaClip := clip.Rect(area).Push(gtx.Ops)
	event.Op(gtx.Ops, &st.pointerTag)
	paint.Fill(gtx.Ops, color.NRGBA{R: 10, G: 14, B: 20, A: 255})
	cols := int(float32(area.Dx()) / st.cellW)
	rows := int(float32(area.Dy()) / st.cellH)
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if tc, tr := term.Size(); tc != cols || tr != rows {
		term.ResizePixels(cols, rows, int(st.cellW), int(st.cellH))
		st.lastTerm = term
	}
	if st.snap.Cols != cols || st.snap.Rows != rows {
		// One more snapshot after a resize reflects the new dimensions on the next frame.
		areaClip.Pop()
		return
	}
	paint.Fill(gtx.Ops, screenColor(st.snap.Background))
	for y := 0; y < st.snap.Rows; y++ {
		row := st.snap.Cells[y*st.snap.Cols : (y+1)*st.snap.Cols]
		ypos := float32(top) + float32(y)*st.cellH
		for x := 0; x < len(row); {
			c := row[x]
			if c.Cont {
				x++
				continue
			}
			if c.Wide {
				// A wide glyph (CJK, emoji) occupies two terminal columns.
				left := float32(x) * st.cellW
				yRel := ypos
				if c.Selected {
					paint.FillShape(gtx.Ops, color.NRGBA{R: 48, G: 94, B: 160, A: 255}, clip.Rect{Min: image.Pt(int(left+0.5), int(yRel+0.5)), Max: image.Pt(int(left+2*st.cellW+0.5)+1, int(yRel+st.cellH+0.5)+1)}.Op())
				} else if c.BG != st.snap.Background {
					paint.FillShape(gtx.Ops, screenColor(c.BG), clip.Rect{Min: image.Pt(int(left+0.5), int(yRel+0.5)), Max: image.Pt(int(left+2*st.cellW+0.5)+1, int(yRel+st.cellH+0.5)+1)}.Op())
				}
				if strings.TrimSpace(c.Text) != "" {
					off := op.Offset(image.Pt(int(left+0.5), int(yRel+0.5))).Push(gtx.Ops)
					lbl := material.Label(st.th, unit.Sp(float32(fontSize)), c.Text)
					lbl.Font = face
					lbl.Color = screenColor(c.FG)
					lbl.MaxLines = 1
					lbl.Layout(gtx)
					off.Pop()
				}
				x += 2
				continue
			}
			text := c.Text
			fg, bg, selected := c.FG, c.BG, c.Selected
			start := x
			x++
			for x < len(row) {
				n := row[x]
				if n.Wide || n.Cont || n.FG != fg || n.BG != bg || n.Selected != selected {
					break
				}
				text += n.Text
				x++
			}
			left := float32(start) * st.cellW
			if selected {
				paint.FillShape(gtx.Ops, color.NRGBA{R: 48, G: 94, B: 160, A: 255}, clip.Rect{Min: image.Pt(int(left+0.5), int(ypos+0.5)), Max: image.Pt(int(left+float32(x-start)*st.cellW+0.5)+1, int(ypos+st.cellH+0.5)+1)}.Op())
			} else if bg != st.snap.Background {
				paint.FillShape(gtx.Ops, screenColor(bg), clip.Rect{Min: image.Pt(int(left+0.5), int(ypos+0.5)), Max: image.Pt(int(left+float32(x-start)*st.cellW+0.5)+1, int(ypos+st.cellH+0.5)+1)}.Op())
			}
			if strings.TrimSpace(text) == "" {
				continue
			}
			off := op.Offset(image.Pt(int(left+0.5), int(ypos+0.5))).Push(gtx.Ops)
			lbl := material.Label(st.th, unit.Sp(float32(fontSize)), text)
			lbl.Font = face
			lbl.Color = screenColor(fg)
			lbl.MaxLines = 1
			lbl.Layout(gtx)
			off.Pop()
		}
	}
	if st.snap.CursorVisible {
		cx, cy := st.snap.CursorX, st.snap.CursorY
		if cx >= 0 && cx < st.snap.Cols && cy >= 0 && cy < st.snap.Rows {
			paint.FillShape(gtx.Ops, screenColor(st.snap.CursorColor), clip.Rect{Min: image.Pt(int(float32(cx)*st.cellW), int(float32(top)+float32(cy)*st.cellH)), Max: image.Pt(int(float32(cx+1)*st.cellW), int(float32(top)+float32(cy+1)*st.cellH))}.Op())
		}
	}
	areaClip.Pop()
}

func (st *gioState) handleKeys(gtx layout.Context) {
	term := st.activeTerminal()
	for {
		ev, ok := gtx.Event(st.filters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if st.settings != nil {
			if ke.Name == key.NameEscape || (ke.Modifiers&key.ModCtrl != 0 && string(ke.Name) == ",") {
				st.settings = nil
			}
			continue
		}
		if st.menuOpen && ke.Name == key.NameEscape {
			st.menuOpen = false
			continue
		}
		if st.handleShortcut(gtx, ke) {
			continue
		}
		if term == nil {
			continue
		}
		if name := gioKeyName(ke); name != "" {
			term.SendKey(name)
		}
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &st.keyTag})
		if !ok {
			break
		}
		if ed, ok := ev.(key.EditEvent); ok && term != nil {
			term.Send([]byte(ed.Text))
		}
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
		if len(n) == 1 {
			base = strings.ToLower(n)
		} else {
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

// keep unicode imported for future text input; a dynamic shift mapping uses it.
var _ = unicode.IsLetter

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
