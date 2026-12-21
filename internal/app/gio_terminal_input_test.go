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

func TestGioFontFacesCoverChinese(t *testing.T) {
	faces := gioFontFaces()
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	sh.LayoutString(text.Parameters{Font: gfont.Font{Typeface: "Go Mono"}, PxPerEm: fixed.I(13), MaxWidth: 1000}, "中文")
	n := 0
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		n++
		if float32(g.Advance)/64 < 12 {
			t.Fatalf("CJK glyph %d advance=%v is tofu, not a real glyph", n, g.Advance)
		}
	}
	if n != 2 {
		t.Fatalf("Chinese produced %d glyphs, want 2 (fallback missing)", n)
	}
}

func TestGioSnapshotWideCells(t *testing.T) {
	term := gioTestTerminal(t)
	term.Feed([]byte("中文\r\n"))
	var snap terminal.ScreenSnapshot
	if err := term.Snapshot(&snap); err != nil {
		t.Fatal(err)
	}
	wide, cont := 0, 0
	for _, c := range snap.Cells {
		if c.Wide {
			wide++
		}
		if c.Cont {
			cont++
		}
	}
	if wide != 2 || cont != 2 {
		t.Fatalf("wide=%d cont=%d, want 2/2", wide, cont)
	}
}
