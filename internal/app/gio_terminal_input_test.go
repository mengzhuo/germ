package app

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal"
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
