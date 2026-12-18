package render

import (
	"testing"

	"github.com/mengzhuo/govt"
)

func TestBufferedTrackerDirtyRows(t *testing.T) {
	term := govt.New(govt.Options{Cols: 8, Rows: 3})
	term.WriteString("hello\r\nworld")
	var tr BufferedTracker
	first := tr.Capture(term)
	if first.Rows[0].Text() != "hello" {
		t.Fatalf("first row = %q", first.Rows[0].Text())
	}
	second := tr.Capture(term)
	for i, dirty := range second.Dirty {
		if dirty {
			t.Fatalf("unchanged row %d dirty", i)
		}
	}
	term.WriteString("\r\nx")
	third := tr.Capture(term)
	if !third.Dirty[2] {
		t.Fatalf("changed row dirty = %v", third.Dirty)
	}
	if first.Rows[0].Text() != "hello" {
		t.Fatalf("first row changed: %q", first.Rows[0].Text())
	}
}
