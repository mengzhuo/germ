package app

// Gio design tokens and drawing primitives. Every chrome color is derived
// from the active terminal theme, so the window reads as one surface instead
// of a set of unrelated dark panels.

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	gfont "gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/nsgo-dev/nsgo/base/terminal"
)

// gioColors is the chrome palette. base is the terminal background and the
// whole window is built by mixing a few steps toward the foreground.
type gioColors struct {
	dark bool

	base    color.NRGBA // terminal background; the active tab also uses it
	bar     color.NRGBA // tab strip, just off the terminal surface
	surface color.NRGBA // settings sidebar, cards
	raised  color.NRGBA // settings dialog
	overlay color.NRGBA // menus, pickers, popovers

	text  color.NRGBA
	muted color.NRGBA
	faint color.NRGBA

	border       color.NRGBA
	borderStrong color.NRGBA

	accent     color.NRGBA
	onAccent   color.NRGBA
	accentSoft color.NRGBA

	hover   color.NRGBA // translucent, painted over whatever is beneath
	pressed color.NRGBA

	selection color.NRGBA
	shadow    color.NRGBA
}

func gioRGB(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 255} }

func gioScreenColor(c terminal.ScreenColor) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
}

func gioWithAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// gioExpand grows a rectangle by n pixels on every side.
func gioExpand(r image.Rectangle, n int) image.Rectangle {
	return image.Rect(r.Min.X-n, r.Min.Y-n, r.Max.X+n, r.Max.Y+n)
}

func gioMix(a, b color.NRGBA, t float64) color.NRGBA {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	lerp := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: 255}
}

func gioLinear(v uint8) float64 {
	x := float64(v) / 255
	if x <= 0.04045 {
		return x / 12.92
	}
	return math.Pow((x+0.055)/1.055, 2.4)
}

func gioluminance(c color.NRGBA) float64 {
	return 0.2126*gioLinear(c.R) + 0.7152*gioLinear(c.G) + 0.0722*gioLinear(c.B)
}

// gioContrast is the WCAG contrast ratio between two opaque colors.
func gioContrast(a, b color.NRGBA) float64 {
	la, lb := gioluminance(a), gioluminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// gioEnsureContrast moves fg toward white or black until it reads against bg.
// When even black or white cannot reach want (a mid-gray background), it
// returns whichever extreme reaches the higher contrast.
func gioEnsureContrast(fg, bg color.NRGBA, want float64) color.NRGBA {
	if gioContrast(fg, bg) >= want {
		return fg
	}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.NRGBA{A: 255}
	target := white
	if gioluminance(bg) >= 0.45 {
		target = black
	}
	if gioContrast(target, bg) < want {
		if gioContrast(white, bg) > gioContrast(black, bg) {
			target = white
		} else {
			target = black
		}
	}
	lo, hi := 0.0, 1.0
	for i := 0; i < 24; i++ {
		mid := (lo + hi) / 2
		if gioContrast(gioMix(fg, target, mid), bg) >= want {
			hi = mid
		} else {
			lo = mid
		}
	}
	return gioMix(fg, target, hi)
}

// gioThemeFromColors builds the chrome palette from a terminal's own colors.
func gioThemeFromColors(bg, fg, accentSrc color.NRGBA) gioColors {
	dark := gioluminance(bg) < 0.2
	to := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	if !dark {
		to = color.NRGBA{A: 255}
	}
	t := gioColors{
		dark:         dark,
		base:         bg,
		bar:          gioMix(bg, to, 0.035),
		surface:      gioMix(bg, to, 0.055),
		raised:       gioMix(bg, to, 0.075),
		overlay:      gioMix(bg, to, 0.10),
		border:       gioMix(bg, to, 0.16),
		borderStrong: gioMix(bg, to, 0.30),
		text:         gioEnsureContrast(fg, bg, 7),
		selection:    gioWithAlpha(accentSrc, 0x66),
		shadow:       color.NRGBA{A: 140},
	}
	t.muted = gioEnsureContrast(gioMix(t.text, bg, 0.36), bg, 4.5)
	t.faint = gioEnsureContrast(gioMix(t.text, bg, 0.60), bg, 3.0)
	accent := accentSrc
	if gioluminance(accent) == 0 {
		accent = gioRGB(0x3b, 0x8e, 0xea)
	}
	t.accent = gioEnsureContrast(accent, bg, 4.5)
	// Keep active-row text (accent on accentSoft) readable: use the lightest
	// tint of the accent that still reaches 4.5:1 against the accent ink.
	t.accentSoft = bg
	for _, k := range []float64{0.22, 0.18, 0.14, 0.10, 0.06} {
		candidate := gioMix(bg, accentSrc, k)
		if gioContrast(t.accent, candidate) >= 4.5 {
			t.accentSoft = candidate
			break
		}
	}
	t.selection = gioWithAlpha(t.accent, 0x55)
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.NRGBA{A: 255}
	if gioContrast(white, t.accent) >= gioContrast(black, t.accent) {
		t.onAccent = white
	} else {
		t.onAccent = black
	}
	if dark {
		t.hover = color.NRGBA{R: 255, G: 255, B: 255, A: 0x1c}
		t.pressed = color.NRGBA{R: 255, G: 255, B: 255, A: 0x30}
	} else {
		t.hover = color.NRGBA{R: 0, G: 0, B: 0, A: 0x12}
		t.pressed = color.NRGBA{R: 0, G: 0, B: 0, A: 0x24}
	}
	return t
}

func gioDefaultTheme(light bool) gioColors {
	if light {
		return gioThemeFromColors(gioRGB(0xff, 0xff, 0xff), gioRGB(0x33, 0x33, 0x33), gioRGB(0x04, 0x51, 0xa5))
	}
	return gioThemeFromColors(gioRGB(0x1e, 0x1e, 0x1e), gioRGB(0xcc, 0xcc, 0xcc), gioRGB(0x3b, 0x8e, 0xea))
}

// gioThemeFromSnapshot uses the terminal background, foreground and the ANSI
// blue as the accent. Falling back to the default pair keeps the first frame
// (before a snapshot exists) in the same family as the terminal.
func gioThemeFromSnapshot(snap *terminal.ScreenSnapshot, light bool) gioColors {
	if snap == nil || snap.Cols == 0 || snap.Rows == 0 {
		return gioDefaultTheme(light)
	}
	bg := gioScreenColor(snap.Background)
	fg := gioScreenColor(snap.Foreground)
	accent := gioScreenColor(snap.Palette[4])
	if gioContrast(accent, bg) < 1.3 {
		accent = gioScreenColor(snap.Palette[12])
	}
	if gioContrast(accent, bg) < 1.3 {
		accent = gioScreenColor(snap.CursorColor)
	}
	if gioContrast(accent, bg) < 1.3 {
		accent = gioRGB(0x3b, 0x8e, 0xea)
	}
	return gioThemeFromColors(bg, fg, accent)
}

// gioLight reports whether the window is in its light appearance. "auto"
// follows the Windows personalization setting.
func (st *gioState) gioLight() bool {
	switch st.a.config().Appearance {
	case "light":
		return true
	case "dark":
		return false
	}
	return gioSystemLight()
}

// gioTerminalTheme is the theme the terminal should use for the current
// appearance. An unset configured theme falls back to the default light or
// dark palette, exactly as the nsgo terminal view did.
func (a *App) gioTerminalTheme(light bool) *terminal.Theme {
	if light {
		if a.lightTheme != nil {
			return a.lightTheme
		}
		return terminal.LightTheme()
	}
	if a.darkTheme != nil {
		return a.darkTheme
	}
	return terminal.DarkTheme()
}

// gioColorsFor is the chrome palette for this frame.
func (st *gioState) gioColorsFor() gioColors {
	if st.snap.Cols > 0 && st.snap.Rows > 0 {
		return gioThemeFromSnapshot(&st.snap, st.gioLight())
	}
	return gioDefaultTheme(st.gioLight())
}

// ---- drawing primitives ----

func gioFillRect(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	paint.FillShape(ops, c, clip.Rect(r).Op())
}

func gioFillRound(ops *op.Ops, r image.Rectangle, radius int, c color.NRGBA) {
	if r.Empty() {
		return
	}
	defer clip.UniformRRect(r, radius).Push(ops).Pop()
	paint.Fill(ops, c)
}

func gioStrokeRound(ops *op.Ops, r image.Rectangle, radius int, width float32, c color.NRGBA) {
	if r.Empty() || width <= 0 {
		return
	}
	inset := int(math.Ceil(float64(width / 2)))
	rr := r.Inset(inset)
	if rr.Empty() {
		return
	}
	rad := radius - inset
	if rad < 0 {
		rad = 0
	}
	p := clip.RRect{Rect: rr, SE: rad, SW: rad, NE: rad, NW: rad}.Path(ops)
	paint.FillShape(ops, c, clip.Stroke{Path: p, Width: width}.Op())
}

func gioFillCircle(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	paint.FillShape(ops, c, clip.Ellipse(r).Op(ops))
}

func gioStrokeCircle(ops *op.Ops, r image.Rectangle, width float32, c color.NRGBA) {
	if r.Empty() || width <= 0 {
		return
	}
	paint.FillShape(ops, c, clip.Stroke{Path: clip.Ellipse(r).Path(ops), Width: width}.Op())
}

func gioLine(ops *op.Ops, x1, y1, x2, y2, width float32, c color.NRGBA) {
	if width <= 0 {
		return
	}
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x1, y1))
	p.LineTo(f32.Pt(x2, y2))
	paint.FillShape(ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
}

func gioHairline(ops *op.Ops, x0, x1, y, h int, c color.NRGBA) {
	gioFillRect(ops, image.Rect(x0, y, x1, y+h), c)
}

// ---- text ----

func gioText(gtx layout.Context, th *material.Theme, size float32, weight gfont.Weight, c color.NRGBA, text string, maxLines int) layout.Dimensions {
	lbl := material.Label(th, unit.Sp(size), text)
	lbl.Color = c
	lbl.Font.Weight = weight
	lbl.MaxLines = maxLines
	if maxLines == 1 {
		lbl.Truncator = "…"
	}
	return lbl.Layout(gtx)
}

// gioTextAt draws text at an absolute position in the current window.
func gioTextAt(gtx layout.Context, th *material.Theme, text string, at image.Point, maxW int, size float32, weight gfont.Weight, c color.NRGBA, maxLines int) layout.Dimensions {
	ctx := gtx
	if maxW > 0 {
		ctx.Constraints = layout.Constraints{Max: image.Pt(maxW, 1<<24)}
	}
	if ctx.Constraints.Max.X < 1 {
		ctx.Constraints.Max.X = 1
	}
	off := op.Offset(at).Push(gtx.Ops)
	defer off.Pop()
	return gioText(ctx, th, size, weight, c, text, maxLines)
}

// gioMeasureText measures text without emitting it.
func gioMeasureText(gtx layout.Context, th *material.Theme, size float32, weight gfont.Weight, text string, maxW, maxLines int) image.Point {
	if text == "" {
		return image.Point{}
	}
	ctx := gtx
	if maxW < 1 {
		maxW = 1 << 20
	}
	ctx.Constraints = layout.Constraints{Max: image.Pt(maxW, 1<<24)}
	m := op.Record(gtx.Ops)
	lbl := material.Label(th, unit.Sp(size), text)
	lbl.Font.Weight = weight
	lbl.MaxLines = maxLines
	if maxLines == 1 {
		lbl.Truncator = "…"
	}
	d := lbl.Layout(ctx)
	m.Stop()
	return d.Size
}

// gioTooltip draws a small floating caption, used by icon buttons in the
// tab strip. The caller places it after the rest of the chrome so it is on
// top of every other control.
func gioTooltip(gtx layout.Context, th *material.Theme, t gioColors, text string, at image.Point) {
	if text == "" {
		return
	}
	sz := gioMeasureText(gtx, th, 11, gfont.Normal, text, 1<<20, 1)
	r := image.Rectangle{Min: at, Max: at.Add(image.Pt(sz.X+20, sz.Y+12))}
	gioFillRound(gtx.Ops, r, gtx.Dp(unit.Dp(6)), t.overlay)
	gioStrokeRound(gtx.Ops, r, gtx.Dp(unit.Dp(6)), 1, t.border)
	gioTextAt(gtx, th, text, image.Pt(r.Min.X+10, r.Min.Y+5), r.Dx()-20, 11, gfont.Normal, t.text, 1)
}

// gioIconSliders draws the settings icon: three lines with little knobs.
func gioIconSliders(ops *op.Ops, r image.Rectangle, c color.NRGBA, w float32) {
	mid := r.Dy() / 2
	x0, x1 := r.Min.X+2, r.Max.X-2
	ys := []int{r.Min.Y + mid - 5, r.Min.Y + mid, r.Min.Y + mid + 5}
	knob := []float32{0.72, 0.30, 0.58}
	for i, y := range ys {
		gioLine(ops, float32(x0), float32(y), float32(x1), float32(y), w, c)
		kx := float32(x0) + (float32(x1-x0))*knob[i]
		d := float32(3.2)
		gioFillCircle(ops, image.Rect(int(kx-d), y-int(d), int(kx+d)+1, y+int(d)+1), c)
	}
}

// gioIconPlus draws a plus with two strokes.
func gioIconPlus(ops *op.Ops, r image.Rectangle, c color.NRGBA, w float32) {
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	arm := (r.Dx() - 12) / 2
	if arm < 2 {
		arm = 2
	}
	gioLine(ops, float32(cx-arm), float32(cy), float32(cx+arm), float32(cy), w, c)
	gioLine(ops, float32(cx), float32(cy-arm), float32(cx), float32(cy+arm), w, c)
}

// gioIconCross draws a close mark.
func gioIconCross(ops *op.Ops, r image.Rectangle, c color.NRGBA, w float32) {
	pad := r.Dx() / 4
	gioLine(ops, float32(r.Min.X+pad), float32(r.Min.Y+pad), float32(r.Max.X-pad), float32(r.Max.Y-pad), w, c)
	gioLine(ops, float32(r.Max.X-pad), float32(r.Min.Y+pad), float32(r.Min.X+pad), float32(r.Max.Y-pad), w, c)
}

// gioIconChevron draws a down-pointing chevron.
func gioIconChevron(ops *op.Ops, r image.Rectangle, c color.NRGBA, w float32, up bool) {
	l, rr := r.Min.X+r.Dx()/4, r.Max.X-r.Dx()/4
	top, bot := r.Min.Y+r.Dy()/3, r.Max.Y-r.Dy()/3
	if up {
		top, bot = bot, top
	}
	midx := (l + rr) / 2
	gioLine(ops, float32(l), float32(top), float32(midx), float32(bot), w, c)
	gioLine(ops, float32(rr), float32(top), float32(midx), float32(bot), w, c)
}

// gioIconCheck draws a tick inside r.
func gioIconCheck(ops *op.Ops, r image.Rectangle, c color.NRGBA, w float32) {
	a := image.Pt(r.Min.X+r.Dx()/5, r.Min.Y+r.Dy()/2+1)
	b := image.Pt(r.Min.X+r.Dx()*2/5, r.Max.Y-r.Dy()/4)
	d := image.Pt(r.Max.X-r.Dx()/5, r.Min.Y+r.Dy()/4)
	gioLine(ops, float32(a.X), float32(a.Y), float32(b.X), float32(b.Y), w, c)
	gioLine(ops, float32(b.X), float32(b.Y), float32(d.X), float32(d.Y), w, c)
}

// gioKeycap draws a shortcut in a small outlined keycap.
func gioKeycap(gtx layout.Context, th *material.Theme, t gioColors, text string, at image.Point, h int) int {
	if text == "" {
		return 0
	}
	sz := gioMeasureText(gtx, th, 10.5, gfont.Normal, text, 1<<20, 1)
	w := sz.X + 12
	r := image.Rectangle{Min: at, Max: image.Pt(at.X+w, at.Y+h)}
	gioFillRound(gtx.Ops, r, 5, t.hover)
	gioStrokeRound(gtx.Ops, r, 5, 1, t.border)
	gioTextAt(gtx, th, text, image.Pt(r.Min.X+6, r.Min.Y+(h-sz.Y)/2), w-12, 10.5, gfont.Normal, t.muted, 1)
	return w
}

// gioShortcutText renders internal shortcut names ("ctrl+shift+t") as the
// platform shows them: Ctrl+Shift+T.
func gioShortcutText(s string) string {
	if s == "" {
		return ""
	}
	parts := splitPlus(s)
	for i, p := range parts {
		switch p {
		case "ctrl", "Ctrl":
			parts[i] = "Ctrl"
		case "shift", "Shift":
			parts[i] = "Shift"
		case "alt", "Alt":
			parts[i] = "Alt"
		default:
			parts[i] = upperFirst(p)
		}
	}
	return joinPlus(parts)
}

func splitPlus(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '+' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func joinPlus(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += "+"
		}
		out += p
	}
	return out
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	if s[0] >= 'a' && s[0] <= 'z' {
		return string(s[0]-'a'+'A') + s[1:]
	}
	return s
}
