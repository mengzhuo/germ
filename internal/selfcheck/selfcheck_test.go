package selfcheck

import "testing"

// TestHasLine looks for a line of a screen that is exactly the marker, so
// the echo of the typed command does not count as its output.
func TestHasLine(t *testing.T) {
	screen := "$ echo germ-selfcheck-ok\r\ngerm-selfcheck-ok\r\n$ "
	if !hasLine(screen, Marker) {
		t.Fatal("hasLine missed the marker's own line")
	}
	if hasLine("$ echo germ-selfcheck-ok\r\n", Marker) {
		t.Fatal("hasLine counted the echo")
	}
	if hasLine("", Marker) {
		t.Fatal("hasLine found the marker on an empty screen")
	}
}

// TestTail keeps the end of a screen for a report.
func TestTail(t *testing.T) {
	if got := tail("a\nb\nc\nd", 2); got != "c\nd" {
		t.Errorf("tail = %q", got)
	}
	if got := tail("only", 3); got != "only" {
		t.Errorf("tail of a short screen = %q", got)
	}
}

// TestIndent prefixes the lines it keeps.
func TestIndent(t *testing.T) {
	if got := indent("a\n\nb", "  "); got != "  a\n\n  b" {
		t.Errorf("indent = %q", got)
	}
}
