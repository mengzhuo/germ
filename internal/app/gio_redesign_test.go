package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/mengzhuo/germ/internal/config"
	ui "github.com/mengzhuo/germ/internal/settingsui"
	"github.com/mengzhuo/germ/internal/terminal"
)

func TestGioThemeTextContrast(t *testing.T) {
	for _, light := range []bool{false, true} {
		th := gioDefaultTheme(light)
		if got := gioContrast(th.text, th.base); got < 7 {
			t.Errorf("light=%v text contrast %.2f, want >= 7", light, got)
		}
		if got := gioContrast(th.muted, th.base); got < 4.5 {
			t.Errorf("light=%v muted contrast %.2f, want >= 4.5", light, got)
		}
		if got := gioContrast(th.accent, th.base); got < 4.5 {
			t.Errorf("light=%v accent contrast %.2f, want >= 4.5", light, got)
		}
		if got := gioContrast(th.accent, th.accentSoft); got < 4.5 {
			t.Errorf("light=%v accent on accentSoft %.2f, want >= 4.5", light, got)
		}
	}
}

func TestGioUIThemeSeedBuildsSurfaces(t *testing.T) {
	dark := gioThemeFromColors(gioRGB(0x10, 0x12, 0x18), gioRGB(0xd0, 0xd4, 0xdc), gioRGB(0x40, 0x90, 0xff))
	light := gioThemeFromColors(gioRGB(0xf6, 0xf3, 0xec), gioRGB(0x30, 0x30, 0x30), gioRGB(0x10, 0x50, 0x90))
	if !dark.dark || light.dark {
		t.Fatalf("dark flags = %v/%v", dark.dark, light.dark)
	}
	if gioluminance(dark.raised) <= gioluminance(dark.base) {
		t.Fatal("dark surfaces should rise toward light")
	}
	if gioluminance(light.raised) >= gioluminance(light.base) {
		t.Fatal("light surfaces should step darker")
	}
	if gioContrast(light.text, light.base) < 7 {
		t.Fatal("light text lost contrast")
	}
}

// A modal scrim is a full-window clickable. Wheel events must still reach
// the terminal-area pointer handler that scrolls the settings page behind it.
func TestGioSettingsWheelScrollsBehindScrim(t *testing.T) {
	st, r := newGioInputHarness(t)
	st.openGioSettings()
	for i := range st.settings.cats {
		if st.settings.cats[i].ID == "terminal" {
			st.settings.category = i
		}
	}
	const w, h = 1180, 760
	draw := func(now time.Time) layout.Context {
		gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(w, h)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now}
		area := clip.Rect(image.Rect(0, 44, w, h)).Push(gtx.Ops)
		event.Op(gtx.Ops, &st.pointerTag)
		area.Pop()
		st.drawGioSettings(gtx)
		st.handlePointers(gtx)
		r.Frame(gtx.Ops)
		gtx.Ops.Reset()
		return gtx
	}
	now := time.Unix(10, 0)
	draw(now)
	draw(now)
	before := st.settings.scroll
	r.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(600, 400), Scroll: f32.Pt(0, 1)})
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(w, h)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now}
	st.handlePointers(gtx)
	if st.settings.scroll <= before {
		t.Fatalf("wheel down did not advance the settings view: %d -> %d", before, st.settings.scroll)
	}
}
func TestGioTerminalWheelDirection(t *testing.T) {
	st, _ := newGioInputHarness(t)
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	if n := st.gioWheelLines(gtx, 120); n >= 0 {
		t.Fatalf("wheel down rows = %d, want negative (toward newer output)", n)
	}
	st.wheelAcc = 0
	if n := st.gioWheelLines(gtx, -120); n <= 0 {
		t.Fatalf("wheel up rows = %d, want positive (toward older output)", n)
	}
	st.a.updateConfig(func(c *config.Config) { c.WheelDirection = config.WheelDirectionInverted })
	st.wheelAcc = 0
	if n := st.gioWheelLines(gtx, 120); n <= 0 {
		t.Fatalf("inverted wheel down rows = %d, want positive", n)
	}
	st.a.updateConfig(func(c *config.Config) { c.WheelDirection = config.WheelDirectionNormal; c.WheelSpeed = 2 })
	st.wheelAcc = 0
	if n := st.gioWheelLines(gtx, 120); n >= 0 || n > -5 {
		t.Fatalf("double-speed wheel down rows = %d, want faster than normal", n)
	}
}
func TestGioTerminalInkUsesTerminalColors(t *testing.T) {
	bg := gioRGB(0x1e, 0x1e, 0x1e)
	srgbfg := terminal.ScreenColor{R: 0x55, G: 0x55, B: 0x55}
	screenbg := terminal.ScreenColor{R: 0x1e, G: 0x1e, B: 0x1e}
	c := terminal.ScreenCell{FG: srgbfg, BG: screenbg}
	want := gioScreenColor(srgbfg)
	if got := gioTerminalCellInk(c, color.NRGBA{}, color.NRGBA{}, false, 0); got != want {
		t.Fatalf("plain ink = %v, want the snapshot colour %v", got, want)
	}
	if ui := gioEnsureContrast(want, bg, 7); ui == want {
		t.Fatal("test setup: the low-contrast foreground should differ from the UI text token")
	}
	c.Faint = true
	if got, mix := gioTerminalCellInk(c, color.NRGBA{}, color.NRGBA{}, false, 0), gioMix(want, bg, 0.5); got != mix {
		t.Fatalf("faint ink = %v, want the 50%% fade %v", got, mix)
	}
	c.Faint, c.Selected = false, true
	sel := gioRGB(0x10, 0x20, 0x30)
	if got := gioTerminalCellInk(c, color.NRGBA{}, sel, true, 0); got != sel {
		t.Fatalf("selected ink = %v, want themed SelectionText %v", got, sel)
	}
	if got := gioTerminalCellInk(c, color.NRGBA{}, sel, false, 0); got != want {
		t.Fatalf("selected ink without SelectionText = %v, want %v", got, want)
	}
}

// TestGioTerminalInkAppliesMinimumContrast restores a behavior the old
// terminal view had and the Gio port dropped: low-contrast text is moved
// toward white/black against its actual cell background. Box/block graphics
// and emoji stay untouched so meters and borders keep the program's colors.
func TestGioTerminalInkAppliesMinimumContrast(t *testing.T) {
	c := terminal.ScreenCell{
		FG: terminal.ScreenColor{R: 0x87, G: 0x5f, B: 0x5f},
		BG: terminal.ScreenColor{R: 0x26, G: 0x24, B: 0x27},
	}
	plain := gioTerminalCellInk(c, color.NRGBA{}, color.NRGBA{}, false, 0)
	got := gioTerminalCellInk(c, color.NRGBA{}, color.NRGBA{}, false, 4.5)
	want := gioScreenColor(terminal.MinimumContrast(c.FG, c.BG, 4.5))
	if got != want {
		t.Fatalf("minimum-contrast ink = %v, want %v from its cell background", got, want)
	}
	if got == plain {
		t.Fatal("minimumContrast 4.5 did not change a low-contrast foreground")
	}
	// The old renderer deliberately keeps geometry glyphs at the program's color.
	for _, text := range []string{"─", "█", "\ue0b0", "✓"} {
		g := c
		g.Text = text
		if got := gioTerminalCellInk(g, color.NRGBA{}, color.NRGBA{}, false, 4.5); got != plain {
			t.Fatalf("graphics/emoji %q was contrast-adjusted to %v", text, got)
		}
	}
	// Faint uses the cell background (not the screen default) before contrast.
	f := c
	f.Faint = true
	adj := gioMix(plain, gioScreenColor(c.BG), 0.5)
	wantFaint := gioScreenColor(terminal.MinimumContrast(screenColorFromNRGBA(adj), c.BG, 4.5))
	if got := gioTerminalCellInk(f, color.NRGBA{}, color.NRGBA{}, false, 4.5); got != wantFaint {
		t.Fatalf("faint+contrast ink = %v, want %v", got, wantFaint)
	}
}

func TestGioUIThemeIndependentOfTerminalSnapshot(t *testing.T) {
	st, _ := newGioInputHarness(t)
	st.a.mu.Lock()
	st.a.cfg.Appearance = "dark"
	st.a.mu.Unlock()
	before := st.gioColorsFor()
	st.snap = terminal.ScreenSnapshot{
		Cols: 2, Rows: 1,
		Background: terminal.ScreenColor{R: 0xfa, G: 0xf0, B: 0xd0},
		Foreground: terminal.ScreenColor{R: 0x20, G: 0x18, B: 0x10},
	}
	st.snap.Palette[4] = terminal.ScreenColor{R: 0xcc, G: 0x22, B: 0x44}
	if after := st.gioColorsFor(); after != before {
		t.Fatal("the UI theme changed with the terminal snapshot")
	}
	st.a.mu.Lock()
	st.a.cfg.Appearance = "light"
	st.a.mu.Unlock()
	light := st.gioColorsFor()
	if light == before {
		t.Fatal("light and dark UI themes are identical")
	}
	if before.dark == false || light.dark == true {
		t.Fatalf("dark flags = %v/%v", before.dark, light.dark)
	}
}

// TestGioThemePickerClearsStalePaletteOverride is the fix for the Appearance
// page still showing old ANSI colors after a theme was picked: a saved
// 16-colour override (e.g. from the "standard 16 colors" button) won over the
// chosen Ghostty theme's palette. Picking a theme must clear that override,
// including when the user picks the theme that is already selected.
func TestGioThemePickerClearsStalePaletteOverride(t *testing.T) {
	names := terminal.GhosttyThemes()
	if len(names) == 0 {
		t.Skip("this build knows no themes")
	}
	name := names[0]
	cfg := config.Default()
	cfg.Theme.Dark = name
	cfg.Theme.Palette = append([]string(nil), standardANSIPalette[:]...)
	a := New(Options{Config: cfg})
	var pick ui.Select[string]
	found := false
	for _, cat := range a.settingsCategories(a.messages().Settings) {
		for _, g := range cat.Groups {
			for _, it := range g.Items {
				if it.ID == "dark" {
					pick, found = it.Control.(ui.Select[string])
				}
			}
		}
	}
	if !found {
		t.Fatal("Appearance has no dark theme picker")
	}
	// Picking the already selected theme is an explicit theme choice too.
	pick.OnChange(name)
	if len(a.cfg.Theme.Palette) != 0 {
		t.Fatalf("same-theme pick kept stale palette override: %v", a.cfg.Theme.Palette)
	}
	want, err := terminal.GhosttyTheme(name)
	if err != nil {
		t.Fatal(err)
	}
	if a.darkTheme == nil || a.darkTheme.Palette != want.Palette {
		t.Fatalf("dark theme palette did not follow %q", name)
	}

	// A palette set after the theme pick still survives unrelated edits and
	// re-selecting the same theme without a palette change must leave it alone?
	a.updateConfig(func(c *config.Config) {
		c.Theme.Palette = append([]string(nil), standardANSIPalette[:]...)
	})
	if len(a.cfg.Theme.Palette) != 16 {
		t.Fatal("setting a palette override failed")
	}
	a.updateConfig(func(c *config.Config) { c.Font.Size = 16 })
	if len(a.cfg.Theme.Palette) != 16 {
		t.Fatal("an unrelated edit cleared the user's palette")
	}
}

// TestGioThemeColorChannelOrder guards the 0xRRGGBBAA to NRGBA conversion
// used by the ANSI swatches, selection text and cursor text. An ARGB
// decoding turned #CD3131 into an alpha=0xCD, blue=0xFF colour and made the
// default Terminal palette swatches look like unrelated purple/blue tints.
func TestGioThemeColorChannelOrder(t *testing.T) {
	if got, want := gioThemeColor(terminal.RGB(0xcd3131)), (color.NRGBA{R: 0xcd, G: 0x31, B: 0x31, A: 0xff}); got != want {
		t.Fatalf("theme colour = %v, want RGBA %v", got, want)
	}
	if got, want := gioThemeColor(terminal.Color(0xa5a2a2ff)), (color.NRGBA{R: 0xa5, G: 0xa2, B: 0xa2, A: 0xff}); got != want {
		t.Fatalf("3024 Night foreground = %v, want %v", got, want)
	}
}
