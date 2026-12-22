package app

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mengzhuo/germ/internal/config"
)

func TestApplyConfigPatchSupportsRadialMenu(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	a := New(Options{Config: config.Default(), ConfigPath: path})
	data, err := a.ApplyConfigPatch([]byte(`{"menuStyle":"radial","menuItems":["settings","copy","copy","unknown"],"radialSize":437}`))
	if err != nil {
		t.Fatal(err)
	}
	var got config.Config
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.MenuStyle != "radial" || got.RadialSize != 437 || !reflect.DeepEqual(got.MenuItems, []string{"settings", "copy"}) {
		t.Fatalf("patch response = %+v", got)
	}
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, got) {
		t.Fatalf("file = %+v, response = %+v", loaded, got)
	}
	if got.Version != config.Version {
		t.Fatalf("config version = %d", got.Version)
	}
}

func TestApplyConfigPatchPalette(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	a := New(Options{Config: config.Default(), ConfigPath: path})
	data, err := a.ApplyConfigPatch([]byte(`{"theme":{"palette":["#000000","#111111","#222222","#333333","#444444","#555555","#666666","#777777","#888888","#999999","#aaaaaa","#bbbbbb","#cccccc","#dddddd","#eeeeee","#ffffff"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	var got config.Config
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Theme.Palette) != 16 || a.lightTheme == nil {
		t.Fatalf("valid palette was not applied: %+v", got.Theme)
	}
	if _, err := a.ApplyConfigPatch([]byte(`{"theme":{"palette":["#010203","#111111","#222222","#333333","#444444","#555555","#666666","#777777","#888888","#999999","#aaaaaa","#bbbbbb","#cccccc","#dddddd","#eeeeee","#ffffff"]}}`)); err != nil {
		t.Fatal(err)
	}
	if a.lightTheme.Palette[0] != 0x010203ff {
		t.Fatalf("second palette edit did not reload the theme: %v", a.lightTheme.Palette[0])
	}
	data, err = a.ApplyConfigPatch([]byte(`{"theme":{"palette":["not-a-color"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	got.Theme.Palette = nil // an omitted JSON field must not retain the previous answer
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Theme.Palette) != 0 || len(a.config().Theme.Palette) != 0 || a.lightTheme != nil || a.darkTheme != nil {
		t.Fatalf("invalid palette survived normalization: %v", got.Theme.Palette)
	}
	loaded, err := config.LoadFile(path)
	if err != nil || len(loaded.Theme.Palette) != 0 {
		t.Fatalf("saved invalid palette = %v, %v", loaded.Theme.Palette, err)
	}
}

func TestApplyConfigPatchNormalizesRadialMenu(t *testing.T) {
	a := New(Options{Config: config.Default()})
	data, err := a.ApplyConfigPatch([]byte(`{"menuStyle":"unknown","menuItems":[],"radialSize":999}`))
	if err != nil {
		t.Fatal(err)
	}
	var got config.Config
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.MenuStyle != config.MenuStyleRadial || got.RadialSize != 560 || !reflect.DeepEqual(got.MenuItems, config.DefaultMenuItems()) {
		t.Fatalf("normalized patch = %+v", got)
	}
}
