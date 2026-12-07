package app

import (
	"reflect"
	"testing"
)

func TestNormalizeFontsGroupsSortsAndKeepsCurrent(t *testing.T) {
	got := normalizeFonts([]fontFamily{
		{name: "Zebra Sans"},
		{name: "@Vertical Mono", monospace: true},
		{name: "consolas", monospace: true},
		{name: "Consolas"},
		{name: "Arial"},
		{name: " Cascadia Mono ", monospace: true},
		{name: ""},
	}, "My Missing Font")
	want := []fontFamily{
		{name: "My Missing Font", current: true},
		{name: "Cascadia Mono", monospace: true},
		{name: "consolas", monospace: true},
		{name: "Arial"},
		{name: "Zebra Sans"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fonts = %#v, want %#v", got, want)
	}
}

func TestNormalizeFontsDoesNotDuplicateInstalledCurrent(t *testing.T) {
	got := normalizeFonts([]fontFamily{{name: "Consolas", monospace: true}}, "consolas")
	want := []fontFamily{{name: "Consolas", monospace: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fonts = %#v, want %#v", got, want)
	}
}

func TestNormalizeFontsEmpty(t *testing.T) {
	if got := normalizeFonts(nil, ""); len(got) != 0 {
		t.Fatalf("empty input produced %#v", got)
	}
}
