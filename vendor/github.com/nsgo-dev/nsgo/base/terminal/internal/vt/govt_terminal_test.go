package vt

import (
	"strings"
	"testing"
)

func TestGovtTerminalTextResizeAndResponses(t *testing.T) {
	term, err := NewTerminal(10, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.Write([]byte("hello \x1b[31mred\x1b[0m"))
	if got := term.Text(); !strings.Contains(got, "hello red") {
		t.Fatalf("text = %q", got)
	}
	if err := term.Resize(5, 2, 8, 16); err != nil {
		t.Fatal(err)
	}
	if cols, rows := term.Size(); cols != 5 || rows != 2 {
		t.Fatalf("size = %dx%d", cols, rows)
	}
	var response []byte
	term.effects.WritePTY = func(p []byte) { response = append(response, p...) }
	term.Write([]byte("\x1b[5n"))
	if string(response) != "\x1b[0n" {
		t.Fatalf("response = %q", response)
	}
}

func TestGovtInitialScrollbackBudget(t *testing.T) {
	term, err := NewTerminal(4, 2, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollback(160) // Under one 4-column row, so the cap is one.
	term.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
	if got := term.ScrollbackRows(); got > 2 {
		t.Fatalf("scrollback rows = %d, want at most 2", got)
	}
}

// The public scrollback setting is a byte budget; govt caps rows. A width-aware
// conversion keeps 16 MiB at 120 columns near 16 MiB of cells instead of the
// ~200k rows (1.3 GB) the old /80 approximation asked for.
func TestGovtScrollbackBudgetFollowsWidth(t *testing.T) {
	term, err := NewTerminal(120, 40, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollback(16 << 20)
	for i := 0; i < 5000; i++ {
		term.Write([]byte("0123456789\r\n"))
	}
	rows := term.ScrollbackRows()
	if rows > 16<<20/(120*56) {
		t.Fatalf("scrollback rows = %d, want at most %d", rows, 16<<20/(120*56))
	}
	if rows < 100 {
		t.Fatalf("scrollback rows = %d, want a usable history", rows)
	}
}

func TestGovtTerminalFreeIsSafe(t *testing.T) {
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	term.Free()
	term.Free()
	term.Write([]byte("ignored"))
	if got := term.Text(); got != "" {
		t.Fatalf("text after Free = %q", got)
	}
}
