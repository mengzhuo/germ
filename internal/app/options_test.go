package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/shell"
)

// TestFontMapping checks that the typeface reaches the engine's font.
func TestFontMapping(t *testing.T) {
	got := font(config.Font{Family: "Cascadia Mono", Size: 15, Italic: true})
	if got.Family != "Cascadia Mono" || got.Size != core.Points(15) || !got.Italic {
		t.Fatalf("font is %+v", got)
	}
	if zero := font(config.Font{}); zero.Size != 0 {
		t.Errorf("an unset size gave %v, want the engine's default", zero.Size)
	}
}

// TestRightClickMapping checks every value the setting documents.
func TestRightClickMapping(t *testing.T) {
	cases := map[string]terminal.RightClickAction{
		"menu":          terminal.RightClickContextMenu,
		"paste":         terminal.RightClickPaste,
		"copy":          terminal.RightClickCopy,
		"copy-or-paste": terminal.RightClickCopyOrPaste,
		"ignore":        terminal.RightClickIgnore,
		"":              terminal.RightClickContextMenu,
	}
	for name, want := range cases {
		if got := rightClick(name); got != want {
			t.Errorf("rightClick(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestCursorMapping checks the cursor shapes.
func TestCursorMapping(t *testing.T) {
	cases := map[string]terminal.CursorStyle{
		"block":     terminal.CursorBlock,
		"bar":       terminal.CursorBar,
		"underline": terminal.CursorUnderline,
		"":          terminal.CursorBlock,
	}
	for name, want := range cases {
		if got := cursor(name); got != want {
			t.Errorf("cursor(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestAppearanceMapping checks that "auto" leaves the system's.
func TestAppearanceMapping(t *testing.T) {
	if _, ok := appearance("auto"); ok {
		t.Error("auto named an appearance")
	}
	if got, ok := appearance("dark"); !ok || got != core.AppearanceDark {
		t.Errorf("dark gave %v, %v", got, ok)
	}
	if got, ok := appearance("light"); !ok || got != core.AppearanceLight {
		t.Errorf("light gave %v, %v", got, ok)
	}
}

// TestPaddingMapping checks the room around the grid.
func TestPaddingMapping(t *testing.T) {
	got := padding(config.Padding{X: 10, Y: 3})
	if got.X != core.Points(10) || got.Y != core.Points(3) {
		t.Fatalf("padding is %+v", got)
	}
}

// TestThemesLoad checks that a name Ghostty themes has loads, and that an
// unknown one is reported instead of breaking the window.
func TestThemesLoad(t *testing.T) {
	names := terminal.GhosttyThemes()
	if len(names) == 0 {
		t.Skip("this build knows no theme names")
	}
	cfg := config.Default()
	cfg.Theme = config.Theme{Name: names[0]}
	light, dark, err := themes(cfg)
	if err != nil {
		t.Fatalf("themes(%q): %v", names[0], err)
	}
	if light == nil || dark == nil {
		t.Fatal("a named theme did not load for both appearances")
	}

	cfg.Theme = config.Theme{Name: "No Such Theme 12345"}
	if _, _, err := themes(cfg); err == nil {
		t.Fatal("an unknown theme name was accepted")
	}
}

// TestThemeNameFor checks that a pair wins over the single name.
func TestThemeNameFor(t *testing.T) {
	pair := config.Theme{Name: "Nord", Light: "GitHub Light Default", Dark: "Dracula"}
	if got := pair.NameFor(true); got != "Dracula" {
		t.Errorf("dark is %q", got)
	}
	if got := pair.NameFor(false); got != "GitHub Light Default" {
		t.Errorf("light is %q", got)
	}
	single := config.Theme{Name: "Nord"}
	if got := single.NameFor(true); got != "Nord" {
		t.Errorf("a single name gave %q", got)
	}
}

// TestMenuHasTheTerminalsActions checks the styled secondary-click menu:
// its groups, icons, the session's actions and the settings panel's way in.
func TestMenuHasTheTerminalsActions(t *testing.T) {
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleList
	cfg.MenuItems = config.AllMenuItems()
	a := New(Options{Config: cfg, Shell: shell.Shell{Name: "Bash"}})
	node := a.menu(&tab{ref: &terminal.Ref{}}, terminal.View{})
	cm, ok := node.(ui.ContextMenu)
	if !ok {
		t.Fatalf("the menu is %T", node)
	}
	trigger, ok := cm.Trigger.(core.View)
	if !ok || len(trigger.Children) != 1 {
		t.Fatalf("the trigger is %T", cm.Trigger)
	}
	if _, ok := trigger.Children[0].(terminal.View); !ok {
		t.Errorf("the trigger holds %T, want the terminal's view", trigger.Children[0])
	}

	var ids []string
	separators := 0
	for _, child := range cm.Children {
		switch c := child.(type) {
		case ui.MenuItem:
			if c.Icon == nil {
				t.Errorf("%s has no icon", c.TestID)
			}
			ids = append(ids, c.TestID)
		case ui.MenuSeparator:
			separators++
		}
	}
	want := []string{
		"germ-menu-new-tab", "germ-menu-close-tab",
		"germ-menu-copy", "germ-menu-paste", "germ-menu-select-all", "germ-menu-clear",
		"germ-menu-zoom-in", "germ-menu-zoom-out", "germ-menu-zoom-reset",
		"germ-menu-settings",
	}
	if len(ids) != len(want) {
		t.Fatalf("the menu has %v", ids)
	}
	for i, id := range want {
		if ids[i] != id {
			t.Fatalf("item %d is %q, want %q (menu: %v)", i, ids[i], id, ids)
		}
	}
	if separators != 3 {
		t.Errorf("the menu has %d separators, want 3", separators)
	}
}

// TestMenuCopyNeedsASelection checks that copy is disabled with nothing
// selected, as a terminal's is.
func TestMenuCopyNeedsASelection(t *testing.T) {
	cfg := config.Default()
	cfg.MenuStyle = config.MenuStyleList
	a := New(Options{Config: cfg, Shell: shell.Shell{Name: "Bash"}})
	cm := a.menu(&tab{ref: &terminal.Ref{}}, terminal.View{}).(ui.ContextMenu)
	for _, child := range cm.Children {
		item, ok := child.(ui.MenuItem)
		if !ok || item.TestID != "germ-menu-copy" {
			continue
		}
		if item.Disabled == nil {
			t.Fatal("copy is always enabled")
		}
		if !item.Disabled() {
			t.Error("copy is enabled with nothing selected")
		}
		return
	}
	t.Fatal("the menu has no copy item")
}

// TestMessagesFollowTheLanguage checks that the window's own words change
// with the setting.
func TestMessagesFollowTheLanguage(t *testing.T) {
	zh := New(Options{Config: config.Config{Lang: "zh"}}).msgs
	if zh.NewTab == "" || zh.NewTab == "New tab" {
		t.Fatalf("Chinese messages are %+v", zh)
	}
	en := New(Options{Config: config.Config{Lang: "en"}}).msgs
	if en.NewTab != "New tab" {
		t.Fatalf("English messages are %+v", en)
	}
}

func TestMiddleClickMapping(t *testing.T) {
	cases := map[string]terminal.MiddleClickAction{
		"paste":   terminal.MiddleClickPaste,
		"ignore":  terminal.MiddleClickIgnore,
		"":        terminal.MiddleClickPaste,
		"unknown": terminal.MiddleClickPaste,
	}
	for name, want := range cases {
		if got := middleClick(name); got != want {
			t.Errorf("middleClick(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestWheelMapping(t *testing.T) {
	for _, tc := range []struct {
		rate float64
		want float64
	}{
		{0, 1}, {-1, 1}, {0.5, 0.5}, {2.5, 2.5},
	} {
		if got := wheelSpeed(tc.rate); got != tc.want {
			t.Errorf("wheelSpeed(%v) = %v, want %v", tc.rate, got, tc.want)
		}
	}
	if !wheelInvert(config.WheelDirectionInverted) {
		t.Error("inverted did not invert")
	}
	for _, direction := range []string{"", config.WheelDirectionNormal, "sideways"} {
		if wheelInvert(direction) {
			t.Errorf("wheelInvert(%q) = true", direction)
		}
	}
}

func TestThemesPaletteOverridesOnlyANSI(t *testing.T) {
	cfg := config.Default()
	cfg.Theme.Palette = make([]string, 16)
	for i := range cfg.Theme.Palette {
		cfg.Theme.Palette[i] = "#010203"
	}
	light, dark, err := themes(cfg)
	if err != nil {
		t.Fatal(err)
	}
	plainLight, plainDark := terminal.LightTheme(), terminal.DarkTheme()
	for _, tc := range []struct {
		name string
		got  *terminal.Theme
		base *terminal.Theme
	}{{name: "light", got: light, base: plainLight}, {name: "dark", got: dark, base: plainDark}} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got == nil {
				t.Fatal("missing theme")
			}
			if tc.got.Foreground != tc.base.Foreground || tc.got.Background != tc.base.Background ||
				tc.got.Cursor != tc.base.Cursor || tc.got.CursorText != tc.base.CursorText ||
				tc.got.Selection != tc.base.Selection || tc.got.SelectionText != tc.base.SelectionText {
				t.Fatalf("non-ANSI colors changed: got %+v, base %+v", tc.got, tc.base)
			}
			for i, color := range tc.got.Palette {
				if color != core.RGB(0x010203) {
					t.Fatalf("palette[%d] = %08x", i, uint32(color))
				}
			}
		})
	}
}

func TestThemesPaletteDoesNotMutateNamedTheme(t *testing.T) {
	names := terminal.GhosttyThemes()
	if len(names) == 0 {
		t.Skip("this build knows no theme names")
	}
	before, err := terminal.GhosttyTheme(names[0])
	if err != nil {
		t.Fatal(err)
	}
	original := *before
	cfg := config.Default()
	cfg.Theme.Name = names[0]
	cfg.Theme.Palette = make([]string, 16)
	for i := range cfg.Theme.Palette {
		cfg.Theme.Palette[i] = "#040506"
	}
	light, dark, err := themes(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if light == dark {
		t.Fatal("appearances share a mutable theme")
	}
	light.Palette[0] = core.RGB(0xffffff)
	if dark.Palette[0] != core.RGB(0x040506) {
		t.Fatal("changing one appearance changed the other")
	}
	after, err := terminal.GhosttyTheme(names[0])
	if err != nil {
		t.Fatal(err)
	}
	if *after != original {
		t.Fatal("a palette override mutated the shared Ghostty theme")
	}
}
