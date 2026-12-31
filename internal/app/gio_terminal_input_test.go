package app

import (
	"fmt"
	"io"
	"strings"
	"testing"

	gfont "gioui.org/font"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"github.com/mengzhuo/germ/internal/terminal"
)

func gioTestTerminal(t *testing.T) *terminal.Terminal {
	t.Helper()
	r, w := io.Pipe()
	term, err := terminal.New(terminal.Options{Conn: &gioTestConn{r, w}})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { term.Close() })
	term.Resize(20, 5)
	return term
}

func TestGioTerminalSelectionAndScroll(t *testing.T) {
	term := gioTestTerminal(t)
	term.Feed([]byte("hello\r\nworld"))
	g, err := terminal.NewSelectionGesture()
	if err != nil {
		t.Fatal(err)
	}
	g.Press(term, 0, 0, 0, 0, false)
	g.Drag(term, 4, 0, 40, 8, 20, 5, 8, 20)
	g.Release(term, 4, 0, true)
	if got := term.SelectedText(); !strings.Contains(got, "hello") {
		t.Fatalf("selected text = %q, want hello", got)
	}
	var snap terminal.ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	selected := 0
	for _, c := range snap.Cells {
		if c.Selected {
			selected++
		}
	}
	if selected == 0 {
		t.Fatal("selection not present in screen snapshot")
	}
	term.ClearSelection()
	for i := 0; i < 20; i++ {
		term.Feed([]byte(fmt.Sprintf("line%02d\r\n", i)))
	}
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	term.ScrollByLines(3)
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Rows == 0 {
		t.Fatal("no rows after scroll")
	}
}

// gioShape returns the glyphs Gio's shaper produces for s with face.
func gioShape(sh *text.Shaper, face gfont.Font, s string) []text.Glyph {
	sh.LayoutString(text.Parameters{Font: face, PxPerEm: fixed.I(15), MaxWidth: 1000}, s)
	var glyphs []text.Glyph
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		glyphs = append(glyphs, g)
	}
	return glyphs
}

// TestGioFontFacesCoverChinese checks every terminal style, not just upright
// text: Gio only falls back across faces of the same weight and style. Before
// the fallback variants existed, italic and bold Chinese rendered as tofu.
func TestGioFontFacesCoverChinese(t *testing.T) {
	faces := gioFontFaces()
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	for _, style := range []gfont.Style{gfont.Regular, gfont.Italic} {
		for _, weight := range []gfont.Weight{gfont.Normal, gfont.Bold} {
			glyphs := gioShape(sh, gfont.Font{Typeface: "Go Mono", Style: style, Weight: weight}, "中文")
			if len(glyphs) != 2 {
				t.Fatalf("%v %v: Chinese produced %d glyphs, want 2", style, weight, len(glyphs))
			}
			if glyphs[0].ID == glyphs[1].ID {
				t.Errorf("%v %v: two different Chinese characters share one glyph (tofu)", style, weight)
			}
			for _, g := range glyphs {
				if float32(g.Advance)/64 < 12 {
					t.Fatalf("%v %v: CJK advance=%v is missing, not a real glyph", style, weight, g.Advance)
				}
			}
		}
	}
}

// TestGioFontFacesCoverSymbols guards the fallback that makes symbols and
// box-drawing real glyphs instead of tofu; these are common in TUIs.
func TestGioFontFacesCoverSymbols(t *testing.T) {
	faces := gioFontFaces()
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	const symbols = "✓→•…─│┌┐└┘█▀▄"
	glyphs := gioShape(sh, gfont.Font{Typeface: "Go Mono"}, symbols)
	if len(glyphs) != len([]rune(symbols)) {
		t.Fatalf("%d glyphs for %d symbols", len(glyphs), len([]rune(symbols)))
	}
	missing := gioShape(sh, gfont.Font{Typeface: "Go Mono"}, "\uE000")
	if len(missing) == 1 {
		for _, g := range glyphs {
			if g.ID == missing[0].ID {
				t.Errorf("a terminal symbol shaped as the missing-glyph tofu")
			}
		}
	}
}

// TestGioFontFacesStaysSmall guards the memory-sensitive fallback setup: one
// CJK, one Hangul and one symbol typeface are parsed once and only the weights
// the UI uses are mirrored. Loading the second YaHei face, the 17 MB bold file
// or nine weights parsed into ~188 MB of retained font tables after shaping.
func TestGioFontFacesStaysSmall(t *testing.T) {
	if faces := gioFontFaces(); len(faces) > 40 {
		t.Fatalf("font fallback has %d faces, want at most 40", len(faces))
	}
}

// TestGioFontFamilySelectionLoadsIntoTerminalShaper covers the wiring the
// font picker needs: Gio resolves a family only among faces loaded into its
// shaper, so a pick persists in config but changes nothing until the shaper
// is rebuilt with that family's file.
func TestGioFontFamilySelectionLoadsIntoTerminalShaper(t *testing.T) {
	if fontFileForFamily("Consolas") == "" {
		t.Skip("Consolas is not installed")
	}
	st, _ := newGioInputHarness(t)
	st.measuredPx, st.cellW = 1234, 42
	st.a.mu.Lock()
	st.a.cfg.Font.Family = "Consolas"
	st.a.mu.Unlock()
	st.syncGioFonts()
	if st.fontFamily != "Consolas" {
		t.Fatalf("effective family = %q, want Consolas", st.fontFamily)
	}
	if st.measuredPx != 0 || st.cellW != 0 {
		t.Fatal("font-family change did not invalidate the measured cell")
	}
	picked := gioShape(st.th.Shaper, gfont.Font{Typeface: gfont.Typeface(st.fontFamily)}, "abc")
	mono := gioShape(st.th.Shaper, gfont.Font{Typeface: "Go Mono"}, "abc")
	if len(picked) != 3 || len(mono) != 3 {
		t.Fatalf("picked glyphs=%d Go Mono glyphs=%d, want 3 each", len(picked), len(mono))
	}
	if picked[0].ID == mono[0].ID {
		t.Fatal("the shaper still renders Go Mono after picking Consolas")
	}
	// Chinese still needs the fallback faces; a selected Latin family must
	// not lose them.
	if cjk := gioShape(st.th.Shaper, gfont.Font{Typeface: gfont.Typeface(st.fontFamily)}, "中文"); len(cjk) != 2 {
		t.Fatalf("CJK fallback after picking Consolas = %d glyphs, want 2", len(cjk))
	}
	// A family whose file cannot be loaded must fall back to Go Mono, not to
	// Gio's proportional Go Regular face (which breaks the cell grid).
	st.a.mu.Lock()
	st.a.cfg.Font.Family = "Definitely Not A Font"
	st.a.mu.Unlock()
	st.syncGioFonts()
	if st.fontFamily != "Go Mono" {
		t.Fatalf("missing family resolved to %q, want Go Mono", st.fontFamily)
	}
}

// TestGioSnapshotKeepsProgramColors guards the priority rule: a cell whose
// program set an ANSI palette or a 24-bit colour must keep exactly that
// colour. The theme is only the fallback for cells that request the default
// colour, not a filter over explicit output.
func TestGioSnapshotKeepsProgramColors(t *testing.T) {
	term := gioTestTerminal(t)
	th := &terminal.Theme{
		Foreground: terminal.RGB(0xabcdef),
		Background: terminal.RGB(0x101112),
	}
	th.Palette[1] = terminal.RGB(0x123456)
	term.ApplyTheme(th)
	term.Feed([]byte("\x1b[31mR\x1b[38;2;1;2;3;48;2;4;5;6mX\x1b[0m"))
	var snap terminal.ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	var gotR, gotX *terminal.ScreenCell
	for i := range snap.Cells {
		switch snap.Cells[i].Text {
		case "R":
			gotR = &snap.Cells[i]
		case "X":
			gotX = &snap.Cells[i]
		}
	}
	if gotR == nil || gotX == nil {
		t.Fatalf("test setup: did not find R/X cells (rows=%d)", snap.Rows)
	}
	if want := (terminal.ScreenColor{R: 0x12, G: 0x34, B: 0x56}); gotR.FG != want {
		t.Fatalf("ANSI red/theme palette 1 = %+v, want %+v", gotR.FG, want)
	}
	if want := (terminal.ScreenColor{R: 1, G: 2, B: 3}); gotX.FG != want {
		t.Fatalf("24-bit foreground = %+v, want %+v", gotX.FG, want)
	}
	if want := (terminal.ScreenColor{R: 4, G: 5, B: 6}); gotX.BG != want {
		t.Fatalf("24-bit background = %+v, want %+v", gotX.BG, want)
	}
}

// TestGioSnapshot256ColorPalette drives every SGR 256-colour foreground and
// background index through the terminal core and checks that each one maps
// back to the theme's palette array: 0-15, the 6x6x6 cube at 16-231, and the
// 24-step grayscale at 232-255.
func TestGioSnapshot256ColorPalette(t *testing.T) {
	term := gioTestTerminal(t)
	term.Resize(16, 16)
	var b []byte
	for i := range 256 {
		b = fmt.Appendf(b, "\x1b[%d;%dH\x1b[38;5;%d;48;5;%dmX", i/16+1, i%16+1, i, i)
	}
	term.Feed(b)
	var snap terminal.ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Cols != 16 || snap.Rows != 16 || len(snap.Cells) != 256 {
		t.Fatalf("test setup: snapshot is %dx%d with %d cells, want 16x16", snap.Cols, snap.Rows, len(snap.Cells))
	}
	for i := range 256 {
		c := snap.Cells[i]
		want := snap.Palette[i]
		if c.Text != "X" || c.FG != want || c.BG != want {
			t.Fatalf("palette %d: text=%q FG=%+v BG=%+v, want %+v for both", i, c.Text, c.FG, c.BG, want)
		}
	}
}

// TestGioSnapshotTextAttributes drives the SGR attributes that make terminal
// characters look different (not only their colour) and verifies the snapshot
// carries every flag to the Gio renderer.
func TestGioSnapshotTextAttributes(t *testing.T) {
	term := gioTestTerminal(t)
	term.Feed([]byte("\x1b[1mA\x1b[0m\x1b[3mB\x1b[0m\x1b[4mC\x1b[0m\x1b[9mD\x1b[0m\x1b[53mE\x1b[0m\x1b[7mF\x1b[0m\x1b[8mG\x1b[0m\x1b[2mH\x1b[0m\x1b[5mI\x1b[0m"))
	var snap terminal.ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Cells) < 9 {
		t.Fatalf("test setup: %d cells", len(snap.Cells))
	}
	want := []terminal.ScreenCell{
		{Text: "A", Bold: true},
		{Text: "B", Italic: true},
		{Text: "C", Underline: true},
		{Text: "D", Strikethrough: true},
		{Text: "E", Overline: true},
		{Text: "F"}, // inverse swaps FG/BG in Snapshot; the flag itself is consumed
		{Text: "G", Invisible: true},
		{Text: "H", Faint: true},
		{Text: "I", Blink: true},
	}
	for i := range want {
		got := snap.Cells[i]
		if got.Text != want[i].Text || got.Bold != want[i].Bold || got.Italic != want[i].Italic ||
			got.Underline != want[i].Underline || got.Strikethrough != want[i].Strikethrough ||
			got.Overline != want[i].Overline || got.Invisible != want[i].Invisible ||
			got.Faint != want[i].Faint || got.Blink != want[i].Blink {
			t.Fatalf("cell %d = %+v, want %+v", i, got, want[i])
		}
	}
	// SGR 7 must reach the renderer as swapped colours.
	if got := snap.Cells[5]; got.FG != snap.Background || got.BG != snap.Foreground {
		t.Fatalf("inverse cell F = fg %+v bg %+v, want swapped default fg/bg %+v/%+v", got.FG, got.BG, snap.Background, snap.Foreground)
	}
}

// TestGioCellRunSpanCoversStyleRun is the regression for the text-effect
// screenshot bug: the whole same-style run shares one background, so its span
// must be the number of cells drawn, not just one cell. A style change must
// still split the run.
func TestGioCellRunSpanCoversStyleRun(t *testing.T) {
	bg := terminal.ScreenColor{R: 0x20, G: 0x10, B: 0x30}
	row := make([]terminal.ScreenCell, 6)
	for i := range row {
		row[i] = terminal.ScreenCell{Text: "x", BG: bg}
	}
	end, text := gioCellRun(row, 0)
	if end != 6 || text != "xxxxxx" {
		t.Fatalf("same-style run ended at %d with %q, want 6 xxxxxx", end, text)
	}
	row[3].FG = terminal.ScreenColor{R: 1, G: 2, B: 3}
	end, text = gioCellRun(row, 0)
	if end != 3 || text != "xxx" {
		t.Fatalf("style change split at %d with %q, want 3 xxx", end, text)
	}
	wide := []terminal.ScreenCell{{Text: "中", Wide: true, BG: bg}, {Cont: true, BG: bg}, {Text: "a", BG: bg}}
	end, text = gioCellRun(wide, 0)
	if end != 2 || text != "中" {
		t.Fatalf("wide run ended at %d with %q, want 2 \"中\"", end, text)
	}
	mixed := []terminal.ScreenCell{{Text: "a", BG: bg}, {Text: "b", BG: bg}, {Text: "中", Wide: true, BG: bg}, {Cont: true, BG: bg}, {Text: "e\u0301", BG: bg}}
	end, text = gioCellRun(mixed, 0)
	if end != 2 || text != "ab" {
		t.Fatalf("run before wide ended at %d with %q, want 2 ab", end, text)
	}
	end, text = gioCellRun(mixed, 4)
	if end != 5 || text != "e\u0301" {
		t.Fatalf("grapheme run ended at %d with %q, want 5 combining e", end, text)
	}
	graphemes := []terminal.ScreenCell{{Text: "e\u0301", BG: bg}, {Text: "x", BG: bg}, {Cont: true, BG: bg}}
	end, text = gioCellRun(graphemes, 0)
	if end != 2 || text != "e\u0301x" {
		t.Fatalf("run before continuation ended at %d with %q, want 2 combining e+x", end, text)
	}
}
