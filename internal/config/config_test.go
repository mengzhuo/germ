package config

import (
	"bytes"
	"encoding/gob"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestLoadFileMissingGivesDefaults checks a first run.
func TestLoadFileMissingGivesDefaults(t *testing.T) {
	cfg, err := LoadFile(filepath.Join(t.TempDir(), "config.gob"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	def := Default()
	if !reflect.DeepEqual(cfg, def) {
		t.Fatalf("got %+v, want the defaults %+v", cfg, def)
	}
}

// TestNormalizeRepairsAFile checks that zero and out-of-range values never
// reach the app.
func TestNormalizeRepairsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	bad := Default()
	bad.Font.Size = 900
	bad.Window = Window{Width: 1, Height: 1}
	bad.Scrollback = 0
	bad.MinimumContrast = 99
	if err := Save(path, bad); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	def := Default()
	if cfg.Font.Size != def.Font.Size {
		t.Errorf("font size %v, want %v", cfg.Font.Size, def.Font.Size)
	}
	if cfg.Window.Width != def.Window.Width || cfg.Window.Height != def.Window.Height {
		t.Errorf("window %vx%v, want %vx%v", cfg.Window.Width, cfg.Window.Height, def.Window.Width, def.Window.Height)
	}
	if cfg.Scrollback != def.Scrollback {
		t.Errorf("scrollback %v, want %v", cfg.Scrollback, def.Scrollback)
	}
	if cfg.MinimumContrast != def.MinimumContrast {
		t.Errorf("contrast %v, want %v", cfg.MinimumContrast, def.MinimumContrast)
	}
}

// TestClipboardWriteDefaultsOnAndKeepsOff checks the OSC 52 switch: on until
// someone turns it off, and off after a save and load.
func TestClipboardWriteDefaultsOnAndKeepsOff(t *testing.T) {
	if !Default().ClipboardWrite {
		t.Fatal("the default settings do not let programs write the clipboard")
	}
	path := filepath.Join(t.TempDir(), "config.gob")
	cfg := Default()
	cfg.ClipboardWrite = false
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if loaded.ClipboardWrite {
		t.Error("an explicitly disabled clipboard write came back on")
	}
}

// TestSaveLoadRoundTrip checks that what Germ writes it reads back.
func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.gob")
	want := Default()
	want.Shell = "C:/Program Files/Git/bin/bash.exe"
	want.Args = []string{"--login", "-i"}
	want.Env = []string{"MSYSTEM=MINGW64"}
	want.Font.Family = "Cascadia Mono"
	want.Font.Size = 15
	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if got.Shell != want.Shell || got.Font.Family != want.Font.Family || got.Font.Size != want.Font.Size {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if len(got.Args) != 2 || got.Args[0] != "--login" {
		t.Fatalf("args %v", got.Args)
	}
}

// TestMalformedFileKeepsDefaults checks that a broken gob or legacy JSON
// file never stops Germ from starting.
func TestMalformedFileKeepsDefaults(t *testing.T) {
	for name, body := range map[string][]byte{
		"gob":         []byte("not a germ gob config"),
		"legacy JSON": []byte("{not json"),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.gob")
			if err := os.WriteFile(path, body, 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFile(path)
			if err == nil {
				t.Fatal("LoadFile accepted malformed config")
			}
			if !reflect.DeepEqual(cfg, Default()) {
				t.Fatalf("got %+v, want the defaults", cfg)
			}
		})
	}
}

// TestNormalizeFillsTheChoices checks that a file written before a setting
// existed, or with a value Germ does not know, gets the default: an empty
// string is not a language, an appearance or a click.
func TestNormalizeFillsTheChoices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	bad := Default()
	bad.Lang, bad.Appearance = "fr", "dim"
	bad.Cursor, bad.RightClick = "x", "zap"
	bad.Padding = Padding{}
	if err := Save(path, bad); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	def := Default()
	if cfg.Lang != def.Lang || cfg.Appearance != def.Appearance {
		t.Errorf("language %q, appearance %q", cfg.Lang, cfg.Appearance)
	}
	if cfg.Cursor != def.Cursor || cfg.RightClick != def.RightClick {
		t.Errorf("cursor %q, right click %q", cfg.Cursor, cfg.RightClick)
	}
	if cfg.Padding != def.Padding {
		t.Errorf("padding %+v, want %+v", cfg.Padding, def.Padding)
	}
}

// TestNormalizeKeepsKnownChoices checks that what Germ documents survives.
func TestNormalizeKeepsKnownChoices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	want := Default()
	want.Lang, want.Appearance = "zh", "dark"
	want.Cursor, want.RightClick = "bar", "paste"
	want.Padding = Padding{X: 12, Y: 2}
	want.Theme.Light, want.Theme.Dark = "Nord", "Dracula"
	want.Font.Family, want.Font.Size, want.Font.Italic = "Cascadia Mono", 16, true
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.Lang != "zh" || cfg.Appearance != "dark" || cfg.Cursor != "bar" || cfg.RightClick != "paste" {
		t.Errorf("got %+v", cfg)
	}
	if cfg.Padding.X != 12 || cfg.Padding.Y != 2 {
		t.Errorf("padding %+v", cfg.Padding)
	}
	if cfg.Theme.NameFor(true) != "Dracula" || cfg.Theme.NameFor(false) != "Nord" {
		t.Errorf("themes %+v", cfg.Theme)
	}
	if cfg.Font.Family != "Cascadia Mono" || cfg.Font.Size != 16 || !cfg.Font.Italic {
		t.Errorf("font %+v", cfg.Font)
	}
}

func TestRadialMenuDefaults(t *testing.T) {
	cfg := Default()
	if cfg.Version != Version || cfg.MenuStyle != MenuStyleRadial || cfg.RadialSize != 230 || cfg.RadialPadding != 8 {
		t.Fatalf("defaults = version %d, style %q, size %v, padding %v", cfg.Version, cfg.MenuStyle, cfg.RadialSize, cfg.RadialPadding)
	}
	want := []string{"copy", "paste", "select-all", "clear"}
	if !reflect.DeepEqual(cfg.MenuItems, want) {
		t.Fatalf("menu items = %v, want %v", cfg.MenuItems, want)
	}
	first := DefaultMenuItems()
	first[0] = "settings"
	second := DefaultMenuItems()
	if second[0] != "copy" || cfg.MenuItems[0] != "copy" {
		t.Fatal("a caller changed the shared default menu order")
	}
	if all := AllMenuItems(); len(all) != 10 || all[0] != "new-tab" || all[9] != "settings" {
		t.Fatalf("all menu items = %v", all)
	}
}

func TestMenuItemsNormalizeInUserOrder(t *testing.T) {
	tests := []struct {
		name  string
		items []string
		want  []string
	}{
		{name: "order and hide", items: []string{"settings", "copy", "new-tab"}, want: []string{"settings", "copy", "new-tab"}},
		{name: "unknown and duplicate", items: []string{"copy", "bogus", "copy", "paste"}, want: []string{"copy", "paste"}},
		{name: "nil", items: nil, want: DefaultMenuItems()},
		{name: "empty", items: []string{}, want: DefaultMenuItems()},
		{name: "all unknown", items: []string{"bogus", "other"}, want: DefaultMenuItems()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.MenuItems = tt.items
			cfg.Normalize()
			if !reflect.DeepEqual(cfg.MenuItems, tt.want) {
				t.Fatalf("items = %v, want %v", cfg.MenuItems, tt.want)
			}
		})
	}
}

func TestRadialMenuStyleAndSizeNormalize(t *testing.T) {
	tests := []struct {
		style string
		size  float64
		wantS string
		wantN float64
	}{
		{style: "", size: 0, wantS: "radial", wantN: 230},
		{style: "pie", size: 100, wantS: "radial", wantN: 100},
		{style: "radial", size: 1, wantS: "radial", wantN: 1},
		{style: "radial", size: 0.5, wantS: "radial", wantN: 1},
		{style: "radial", size: -2, wantS: "radial", wantN: 1},
		{style: "radial", size: 900, wantS: "radial", wantN: 560},
		{style: "radial", size: 437, wantS: "radial", wantN: 437},
		{style: "list", size: 280, wantS: "list", wantN: 280},
		{style: "radial", size: math.NaN(), wantS: "radial", wantN: 230},
		{style: "radial", size: math.Inf(1), wantS: "radial", wantN: 560},
		{style: "radial", size: math.Inf(-1), wantS: "radial", wantN: 1},
	}
	for _, tt := range tests {
		cfg := Default()
		cfg.MenuStyle, cfg.RadialSize = tt.style, tt.size
		cfg.Normalize()
		if cfg.MenuStyle != tt.wantS || cfg.RadialSize != tt.wantN {
			t.Errorf("style/size = %q/%v, want %q/%v", cfg.MenuStyle, cfg.RadialSize, tt.wantS, tt.wantN)
		}
	}
}

func TestRadialPaddingNormalize(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  float64
	}{
		{name: "zero is valid", value: 0, want: 0},
		{name: "fractional", value: 12.5, want: 12.5},
		{name: "negative", value: -1, want: 0},
		{name: "maximum", value: 64, want: 64},
		{name: "above maximum", value: 100, want: 64},
		{name: "NaN", value: math.NaN(), want: 8},
		{name: "positive infinity", value: math.Inf(1), want: 8},
		{name: "negative infinity", value: math.Inf(-1), want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.RadialPadding = tt.value
			cfg.Normalize()
			if cfg.RadialPadding != tt.want {
				t.Fatalf("padding = %v, want %v", cfg.RadialPadding, tt.want)
			}
		})
	}
}

func TestRadialPaddingZeroRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	want := Default()
	want.RadialPadding = 0
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.RadialPadding != 0 {
		t.Fatalf("loaded padding = %v, want explicit zero", got.RadialPadding)
	}
}

func TestRadialMenuConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	want := Default()
	want.MenuStyle = MenuStyleRadial
	want.MenuItems = []string{"copy", "paste", "new-tab", "settings"}
	want.RadialSize = 440
	want.RadialPadding = 12.5
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.MenuStyle != want.MenuStyle || got.RadialSize != want.RadialSize ||
		got.RadialPadding != want.RadialPadding || !reflect.DeepEqual(got.MenuItems, want.MenuItems) {
		t.Fatalf("round trip = %+v, want menu %+v", got, want)
	}
}

func TestTerminalMouseDefaultsAndRoundTrip(t *testing.T) {
	def := Default()
	if !def.CopyOnSelect || def.MiddleClick != "paste" {
		t.Fatalf("mouse defaults = copy %v, middle %q", def.CopyOnSelect, def.MiddleClick)
	}

	oldPath := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(oldPath, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := LoadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	if !old.CopyOnSelect || old.MiddleClick != "paste" {
		t.Fatalf("old config defaults = copy %v, middle %q", old.CopyOnSelect, old.MiddleClick)
	}

	path := filepath.Join(t.TempDir(), "config.gob")
	want := Default()
	want.CopyOnSelect = false
	want.MiddleClick = "ignore"
	want.Theme.Palette = make([]string, 16)
	for i := range want.Theme.Palette {
		want.Theme.Palette[i] = "#A1b2C3"
	}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.CopyOnSelect || got.MiddleClick != "ignore" || !reflect.DeepEqual(got.Theme.Palette, want.Theme.Palette) {
		t.Fatalf("mouse and palette round trip = copy %v, middle %q, palette %v", got.CopyOnSelect, got.MiddleClick, got.Theme.Palette)
	}
}

func TestTerminalMouseAndPaletteNormalize(t *testing.T) {
	valid := make([]string, 16)
	for i := range valid {
		valid[i] = "#0102aF"
	}
	tests := []struct {
		name    string
		middle  string
		palette []string
		want    []string
	}{
		{name: "empty", palette: nil},
		{name: "valid", middle: "ignore", palette: valid, want: valid},
		{name: "unknown middle", middle: "select", palette: valid, want: valid},
		{name: "short", palette: valid[:15]},
		{name: "long", palette: append(append([]string(nil), valid...), "#000000")},
		{name: "bad digit", palette: append([]string{"#0102xz"}, valid[1:]...)},
		{name: "short color", palette: append([]string{"#abc"}, valid[1:]...)},
		{name: "missing hash", palette: append([]string{"0102af"}, valid[1:]...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.MiddleClick = tt.middle
			cfg.Theme.Palette = append([]string(nil), tt.palette...)
			cfg.Normalize()
			wantMiddle := tt.middle
			if wantMiddle != "ignore" && wantMiddle != "paste" {
				wantMiddle = "paste"
			}
			if cfg.MiddleClick != wantMiddle || !reflect.DeepEqual(cfg.Theme.Palette, tt.want) {
				t.Fatalf("normalized = middle %q, palette %v; want %q, %v", cfg.MiddleClick, cfg.Theme.Palette, wantMiddle, tt.want)
			}
		})
	}

	cfg := Default()
	cfg.Theme.Palette = valid
	cfg.Normalize()
	cfg.Theme.Palette[0] = "#ffffff"
	if valid[0] != "#0102aF" {
		t.Fatal("normalization aliased the caller's palette")
	}
}

// TestScrollbackLegacyBytesBecomeLines keeps a settings file written before the
// setting counted lines: 16 MiB becomes about 2,500 lines, not 16 million.
func TestScrollbackLegacyBytesBecomeLines(t *testing.T) {
	cfg := Default()
	cfg.Scrollback = 16 << 20
	cfg.Normalize()
	if cfg.Scrollback != ScrollbackLinesDefault {
		t.Fatalf("the old 16 MiB default became %d lines, want %d", cfg.Scrollback, ScrollbackLinesDefault)
	}
	cfg.Scrollback = 8 << 20
	cfg.Normalize()
	if cfg.Scrollback != 1248 {
		t.Fatalf("an 8 MiB budget became %d lines, want 1248", cfg.Scrollback)
	}
	cfg.Scrollback = 50000
	cfg.Normalize()
	if cfg.Scrollback != 50000 {
		t.Fatalf("a line count changed to %d", cfg.Scrollback)
	}
}

// TestLanguageDefaultsToSystem checks a fresh configuration follows the OS
// instead of freezing the first run's language.
func TestLanguageDefaultsToSystem(t *testing.T) {
	if got := Default().Lang; got != LangAuto {
		t.Fatalf("default lang = %q, want %q", got, LangAuto)
	}
	if !reflect.DeepEqual(Langs, []string{LangAuto, "en", "zh"}) {
		t.Fatalf("Langs = %v", Langs)
	}
	cfg := Default()
	cfg.Lang = "fr"
	cfg.Normalize()
	if cfg.Lang != LangAuto {
		t.Fatalf("invalid lang = %q, want the auto default", cfg.Lang)
	}
}
func TestGobFileCarriesFormatVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	want := Default()
	want.Font.Size = 16
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		t.Fatal("Save still wrote JSON")
	}
	var file gobFile
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&file); err != nil {
		t.Fatalf("not a gob envelope: %v", err)
	}
	if file.Magic != configMagic || file.Version != Version || file.Config.Version != Version {
		t.Fatalf("envelope = magic %q version %d config.version %d, want %q %d", file.Magic, file.Version, file.Config.Version, configMagic, Version)
	}
	if file.Config.Font.Size != 16 {
		t.Fatalf("gob payload lost font size: %+v", file.Config.Font)
	}
}

func TestGobRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.gob")
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(gobFile{Magic: configMagic, Version: Version + 1, Config: Default()}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadFile(path)
	if err == nil || !strings.Contains(err.Error(), "unsupported format version") {
		t.Fatalf("LoadFile = %v, want an unsupported version error", err)
	}
}

func TestLegacyJSONMigratesToGob(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "config.json")
	path := filepath.Join(dir, "config.gob")
	body := `{"version":1,"lang":"zh","font":{"size":16,"family":"Cascadia Mono"},"copyOnSelect":false}`
	if err := os.WriteFile(legacy, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Lang != "zh" || loaded.Font.Size != 16 || loaded.Font.Family != "Cascadia Mono" || loaded.CopyOnSelect {
		t.Fatalf("legacy values did not survive: %+v", loaded)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("reading must not write config.gob yet: %v", err)
	}
	migrated, err := LoadOrMigrate(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(migrated, loaded) {
		t.Fatalf("migrated = %+v, want %+v", migrated, loaded)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("LoadOrMigrate did not write config.gob: %v", err)
	}
	var file gobFile
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&file); err != nil {
		t.Fatalf("migrated file is not gob: %v", err)
	}
	if file.Version != Version || file.Config.Version != Version {
		t.Fatalf("migrated version = %d/%d, want %d", file.Version, file.Config.Version, Version)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("legacy config.json was removed: %v", err)
	}
}
