package app

// Gio window shell for the terminal. This file is the beginning of the
// replacement for the nsgo window path: it reuses App session state and
// terminal.Terminal, but draws and routes input through gioui.org.

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"strings"
	"time"
	"unicode"

	gio "gioui.org/app"
	gfont "gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/key"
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

type gioState struct {
	a       *App
	w       *gio.Window
	th      *material.Theme
	ops     op.Ops
	keyTag  struct{}
	filters []event.Filter
	focused bool

	tabClicks []widget.Clickable
	addClick  widget.Clickable

	snap       terminal.ScreenSnapshot
	lastTerm   *terminal.Terminal
	cellW      float32
	cellH      float32
	measuredPx int
	title      string
}

// RunGio opens the Gio-driven window and blocks until it closes.
func (a *App) RunGio() error {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	st := &gioState{a: a, th: th}
	st.filters = []event.Filter{
		key.Filter{Focus: &st.keyTag, Name: key.NameTab},
		key.Filter{Focus: &st.keyTag, Name: key.NameReturn},
		key.Filter{Focus: &st.keyTag, Name: key.NameEnter},
		key.Filter{Focus: &st.keyTag, Name: key.NameSpace},
		key.Filter{Focus: &st.keyTag},
	}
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
	if !st.focused {
		gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
		st.focused = true
	}
	st.handleKeys(gtx)

	// Paint the whole window background first.
	paint.Fill(gtx.Ops, color.NRGBA{R: 18, G: 22, B: 28, A: 255})
	top := st.tabStrip(gtx)
	st.drawTerminal(gtx, top)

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

func (st *gioState) windowTitle() string {
	views, active := st.a.snapshot()
	if active >= 0 && active < len(views) {
		return "Germ — " + views[active].label(active)
	}
	return "Germ"
}

func (st *gioState) tabStrip(gtx layout.Context) int {
	views, active := st.a.snapshot()
	for len(st.tabClicks) < len(views) {
		st.tabClicks = append(st.tabClicks, widget.Clickable{})
	}
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max = image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(34)))
	var children []layout.FlexChild
	for i := range views {
		i := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			click := &st.tabClicks[i]
			label := material.Label(st.th, unit.Sp(14), views[i].label(i))
			if i == active {
				label.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			} else {
				label.Color = color.NRGBA{R: 150, G: 160, B: 175, A: 255}
			}
			label.MaxLines = 1
			gtx.Constraints.Max.X = gtx.Dp(unit.Dp(180))
			gtx.Constraints.Max.Y = gtx.Dp(unit.Dp(34))
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return label.Layout(gtx)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max = image.Pt(gtx.Dp(unit.Dp(34)), gtx.Dp(unit.Dp(34)))
		return material.Button(st.th, &st.addClick, "+").Layout(gtx)
	}))
	dims := layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	for i := range views {
		if st.tabClicks[i].Clicked(gtx) {
			st.a.Activate(i)
		}
	}
	if st.addClick.Clicked(gtx) {
		st.a.Open()
	}
	return dims.Size.Y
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
	if err := term.Snapshot(&st.snap); err != nil {
		return
	}
	cfg := st.a.config()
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
		x := 0
		for x < st.snap.Cols {
			c := st.snap.Cells[y*st.snap.Cols+x]
			text := c.Text
			fg, bg := c.FG, c.BG
			start := x
			x++
			for x < st.snap.Cols {
				n := st.snap.Cells[y*st.snap.Cols+x]
				if n.FG != fg || n.BG != bg {
					break
				}
				text += n.Text
				x++
			}
			left := float32(start) * st.cellW
			ypos := float32(top) + float32(y)*st.cellH
			if bg != st.snap.Background {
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
		if st.handleShortcut(ke) {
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
}

func (st *gioState) handleShortcut(e key.Event) bool {
	if e.Modifiers&key.ModCtrl == 0 {
		return false
	}
	shift := e.Modifiers&key.ModShift != 0
	name := string(e.Name)
	switch {
	case shift && name == "T":
		st.a.Open()
		return true
	case shift && name == "W":
		st.a.CloseActive()
		return true
	case name == string(key.NameTab):
		if shift {
			st.a.Cycle(-1)
		} else {
			st.a.Cycle(1)
		}
		return true
	case !shift && len(name) == 1 && name[0] >= '1' && name[0] <= '9':
		st.a.Activate(int(name[0] - '1'))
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
