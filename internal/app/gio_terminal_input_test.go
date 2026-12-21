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
// CJK typeface is parsed once and only the weights the UI uses are mirrored.
// Loading the second YaHei face, the 17 MB bold file or nine weights parsed
// into ~188 MB of retained font tables after shaping.
func TestGioFontFacesStaysSmall(t *testing.T) {
	if faces := gioFontFaces(); len(faces) > 32 {
		t.Fatalf("font fallback has %d faces, want at most 32", len(faces))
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
