package app

import (
	"testing"

	"github.com/mengzhuo/germ/internal/messages"
	"github.com/nsgo-dev/nsgo/core"
)

func TestMakeFontOptionsGroupsAndPreviews(t *testing.T) {
	m := messages.For("en").Settings
	options := makeFontOptions([]fontFamily{
		{name: "Arial"},
		{name: "Consolas", monospace: true},
	}, "Missing Font", m)
	if len(options) != 3 {
		t.Fatalf("%d options, want 3", len(options))
	}
	groups := []string{m.FontCurrentGroup, m.FontMonospaceGroup, m.FontOtherGroup}
	for i, option := range options {
		if option.Group != groups[i] {
			t.Errorf("option %d group = %q, want %q", i, option.Group, groups[i])
		}
		preview, ok := option.Leading.(core.Text)
		if !ok || preview.Style.FontFamily != option.Value {
			t.Errorf("option %q has preview %#v", option.Value, option.Leading)
		}
	}
}

func TestAppFontsEnumeratesOnce(t *testing.T) {
	a := New(Options{})
	calls := 0
	a.fontSource = func() []fontFamily {
		calls++
		return []fontFamily{{name: "Consolas", monospace: true}}
	}
	_ = a.fonts()
	_ = a.fonts()
	if calls != 1 {
		t.Fatalf("font source called %d times, want once", calls)
	}
}
