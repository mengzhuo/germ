package terminal

import (
	"bytes"
	"testing"

	"github.com/mengzhuo/germ/internal/terminal/internal/vt"
)

func TestScrolledRejectsAmbiguousWrappedIDs(t *testing.T) {
	m := &Mirror{ids: []vt.RowID{{}, {}}}
	if got := m.scrolled([]vt.RowID{{}}, 0); got != -1 {
		t.Fatalf("ambiguous soft-wrapped id scrolled = %d, want -1 (restart)", got)
	}
}

func TestScrolledSingleMatch(t *testing.T) {
	m := &Mirror{ids: []vt.RowID{{}}}
	if got := m.scrolled([]vt.RowID{{}}, 0); got != 0 {
		t.Fatalf("single match scrolled = %d, want 0", got)
	}
}

func TestRestartClearsColorsAndTitle(t *testing.T) {
	m := &Mirror{colors: "cached-colors", title: "cached-title"}
	var out bytes.Buffer
	m.restart(&out, nil, true, 0)
	if m.colors != "" || m.title != "" {
		t.Fatalf("restart kept colors/title: %q %q", m.colors, m.title)
	}
}
