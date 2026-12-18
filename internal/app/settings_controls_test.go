package app

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
)

// settingsControlApp starts the window with a fake session and the
// settings panel open, saving to a temporary file.
func settingsControlApp(t *testing.T) (*App, *nsgotest.App, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	a := New(Options{
		Config:     config.Default(),
		ConfigPath: path,
		Shell:      uiShell(t),
		Open: func(o terminal.Options) (Session, error) {
			return &fakeSession{lastOpt: o}, nil
		},
	})
	a.fontSource = func() []fontFamily {
		return []fontFamily{
			{name: "Arial"},
			{name: "Cascadia Mono", monospace: true},
			{name: "Consolas", monospace: true},
		}
	}
	t.Cleanup(a.Close)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(1200, 800))
	app.Press("id:open-settings")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:germ-settings-panel") })
	return a, app, path
}

// page switches the panel to a category and lets its rows render.
func page(app *nsgotest.App, id string) {
	app.Press("id:settings-nav-" + id)
	app.Settle()
}

// choose picks the index-th option of a select and returns when the
// popup has closed.
func choose(t *testing.T, app *nsgotest.App, id string, index int) {
	t.Helper()
	app.Press("id:" + id)
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:" + id + "-1") })
	option := id + "-" + strconv.Itoa(index)
	app.Press("id:" + option)
	app.Settle()
}

// TestEverySettingsControl walks the whole panel and works each control:
// every select, switch, number and text field, then reads the saved file.
func TestEverySettingsControl(t *testing.T) {
	a, app, path := settingsControlApp(t)

	// General: appearance.
	choose(t, app, "set-appearance", 2) // dark
	if got := a.config().Appearance; got != "dark" {
		t.Errorf("appearance = %q, want dark", got)
	}
	choose(t, app, "set-appearance", 1) // light
	if got := a.config().Appearance; got != "light" {
		t.Errorf("appearance = %q, want light", got)
	}
	choose(t, app, "set-appearance", 0) // back to auto

	// Appearance: both theme pickers.
	page(app, "appearance")
	choose(t, app, "set-theme-dark", 1)
	if a.config().Theme.Dark == "" || a.darkTheme == nil {
		t.Error("choosing a dark theme did not load it")
	}
	choose(t, app, "set-theme-light", 2)
	if a.config().Theme.Light == "" || a.lightTheme == nil {
		t.Error("choosing a light theme did not load it")
	}
	// Back to the terminal's own colors.
	choose(t, app, "set-theme-light", 0)
	if a.config().Theme.Light != "" {
		t.Error("the default option did not clear the light theme")
	}

	// Font: family, size, italic.
	page(app, "font")
	choose(t, app, "set-font-family", 0)
	if got := a.config().Font.Family; got != "Cascadia Mono" {
		t.Errorf("font family = %q", got)
	}
	app.Clear("id:set-font-size")
	app.Type("id:set-font-size", "20")
	app.Submit("id:set-font-size")
	app.Clear("id:set-letter-spacing")
	app.Type("id:set-letter-spacing", "2")
	app.Submit("id:set-letter-spacing")
	if got := a.config().Font.LetterSpacing; got != 2 {
		t.Errorf("letter spacing = %v, want 2", got)
	}
	app.Clear("id:set-line-spacing")
	app.Type("id:set-line-spacing", "3")
	app.Submit("id:set-line-spacing")
	if got := a.config().Font.LineSpacing; got != 3 {
		t.Errorf("line spacing = %v, want 3", got)
	}
	if got := a.config().Font.Size; got != 20 {
		t.Errorf("font size = %v, want 20", got)
	}
	app.Press("id:set-font-italic")
	app.WaitUntil(5*time.Second, func() bool { return a.config().Font.Italic })

	// Terminal: cursor, blink, right click, wheel, scrollbar, scrollback,
	// contrast and both paddings.
	page(app, "terminal")
	choose(t, app, "set-cursor", 1) // bar
	if got := a.config().Cursor; got != "bar" {
		t.Errorf("cursor = %q, want bar", got)
	}
	app.Press("id:set-cursor-blink")
	app.WaitUntil(5*time.Second, func() bool { return a.config().CursorBlink })
	choose(t, app, "set-right-click", 1) // paste
	if got := a.config().RightClick; got != "paste" {
		t.Errorf("right click = %q, want paste", got)
	}
	choose(t, app, "set-right-click", 0) // menu
	// The cursor picture comes from the system's file picker.
	app.PickFiles = func(nsgotest.FilePick) []core.File {
		return []core.File{{Name: "cursor.png", Path: `C:\cursor.png`}}
	}
	app.Press("id:cursor-image-pick")
	app.WaitUntil(5*time.Second, func() bool { return a.config().CursorImage == `C:\cursor.png` })
	app.Press("id:cursor-image-clear")
	app.WaitUntil(5*time.Second, func() bool { return a.config().CursorImage == "" })
	// The glow slider goes through the same update path.
	var glow ui.Slider
	for _, category := range a.settingsCategories(a.messages().Settings) {
		for _, group := range category.Groups {
			for _, item := range group.Items {
				if item.ID == "glow" {
					glow = item.Control.(ui.Slider)
				}
			}
		}
	}
	glow.OnChange(60)
	app.WaitUntil(5*time.Second, func() bool { return a.config().Glow == 60 })
	glow.OnChange(0)
	app.WaitUntil(5*time.Second, func() bool { return a.config().Glow == 0 })
	app.Press("id:set-copy-on-select")
	app.WaitUntil(5*time.Second, func() bool { return !a.config().CopyOnSelect })
	disabled, err := config.LoadFile(path)
	if err != nil || disabled.CopyOnSelect {
		t.Errorf("explicitly disabled selection copy was not saved: %+v, %v", disabled.CopyOnSelect, err)
	}
	choose(t, app, "set-middle-click", 1) // ignore
	if got := a.config().MiddleClick; got != "ignore" {
		t.Errorf("middle click = %q, want ignore", got)
	}
	choose(t, app, "set-middle-click", 0)    // paste
	choose(t, app, "set-wheel-direction", 1) // inverted
	if got := a.config().WheelDirection; got != "inverted" {
		t.Errorf("wheel direction = %q, want inverted", got)
	}
	app.Clear("id:set-wheel-speed")
	app.Type("id:set-wheel-speed", "2.5")
	app.Submit("id:set-wheel-speed")
	if got := a.config().WheelSpeed; got != 2.5 {
		t.Errorf("wheel speed = %v, want 2.5", got)
	}
	app.Press("id:set-copy-on-select")
	app.WaitUntil(5*time.Second, func() bool { return a.config().CopyOnSelect })
	choose(t, app, "set-menu-style", 1) // radial
	app.Clear("id:set-radial-size")
	app.Type("id:set-radial-size", "437")
	app.Submit("id:set-radial-size")
	app.Press("id:set-hide-scrollbar")
	app.WaitUntil(5*time.Second, func() bool { return a.config().HideScrollbar })
	app.Clear("id:set-scrollback")
	app.Type("id:set-scrollback", "32")
	app.Submit("id:set-scrollback")
	if got := a.config().Scrollback; got != 32000 {
		t.Errorf("scrollback = %d, want %d", got, 32000)
	}
	app.Clear("id:set-frame-rate")
	app.Type("id:set-frame-rate", "120")
	app.Submit("id:set-frame-rate")
	if got := a.config().FrameRate; got != 120 {
		t.Errorf("frame rate = %d, want 120", got)
	}
	app.Clear("id:set-redraw-rate")
	app.Type("id:set-redraw-rate", "2")
	app.Submit("id:set-redraw-rate")
	if got := a.config().RedrawRate; got != 2 {
		t.Errorf("redraw rate = %d, want 2", got)
	}
	app.Clear("id:set-contrast")
	app.Type("id:set-contrast", "7")
	app.Submit("id:set-contrast")
	if got := a.config().MinimumContrast; got != 7 {
		t.Errorf("minimum contrast = %v, want 7", got)
	}
	app.Clear("id:set-pad-x")
	app.Type("id:set-pad-x", "12")
	app.Submit("id:set-pad-x")
	if got := a.config().Padding.X; got != 12 {
		t.Errorf("padding x = %v, want 12", got)
	}
	app.Clear("id:set-pad-y")
	app.Type("id:set-pad-y", "8")
	app.Submit("id:set-pad-y")
	if got := a.config().Padding.Y; got != 8 {
		t.Errorf("padding y = %v, want 8", got)
	}

	// Shell: path, arguments, start directory.
	page(app, "shell")
	app.Clear("id:set-shell-path")
	app.Type("id:set-shell-path", `C:\msys64\usr\bin\bash.exe`)
	if got := a.config().Shell; got != `C:\msys64\usr\bin\bash.exe` {
		t.Errorf("shell path = %q", got)
	}
	app.Clear("id:set-shell-args")
	app.Type("id:set-shell-args", "--login")
	if got := a.config().Args; len(got) != 1 || got[0] != "--login" {
		t.Errorf("shell args = %v", got)
	}
	app.Clear("id:set-shell-dir")
	app.Type("id:set-shell-dir", `C:\src`)
	if got := a.config().Dir; got != `C:\src` {
		t.Errorf("shell dir = %q", got)
	}

	// MCP: external control, its address, the token and its regenerate button.
	page(app, "mcp")
	app.Press("id:set-mcp-enabled")
	app.WaitUntil(5*time.Second, func() bool { return !a.config().MCPEnabled })
	app.Clear("id:set-mcp-address")
	app.Type("id:set-mcp-address", "127.0.0.1:24531")
	app.Submit("id:set-mcp-address")
	if got := a.config().MCPAddress; got != "127.0.0.1:24531" {
		t.Errorf("mcp address = %q, want 127.0.0.1:24531", got)
	}
	before := a.config().MCPToken
	app.Press("id:mcp-regenerate")
	app.WaitUntil(5*time.Second, func() bool { return len(a.config().MCPToken) == 32 && a.config().MCPToken != before })

	// General again, last: the language, which rebuilds the panel's own
	// words. The panel must stay open and usable afterwards.
	page(app, "general")
	choose(t, app, "set-language", 1) // zh
	if got := a.messages().NewTab; got != "新建标签页" {
		t.Errorf("after zh the tab button says %q", got)
	}
	if !app.Exists("id:germ-settings-panel") {
		t.Fatal("the language change closed the panel")
	}
	page(app, "font")
	app.Press("id:set-font-italic")
	app.WaitUntil(5*time.Second, func() bool { return !a.config().Font.Italic })

	// The file must hold what the panel did.
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("reading the saved settings: %v", err)
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"appearance", loaded.Appearance, "auto"},
		{"font family", loaded.Font.Family, "Cascadia Mono"},
		{"font size", loaded.Font.Size, 20.0},
		{"italic", loaded.Font.Italic, false},
		{"cursor", loaded.Cursor, "bar"},
		{"cursor blink", loaded.CursorBlink, true},
		{"right click", loaded.RightClick, "menu"},
		{"menu style", loaded.MenuStyle, "radial"},
		{"radial size", loaded.RadialSize, 437.0},
		{"hide scrollbar", loaded.HideScrollbar, true},
		{"scrollback", loaded.Scrollback, 32000},
		{"frame rate", loaded.FrameRate, 120},
		{"redraw rate", loaded.RedrawRate, 2},
		{"wheel speed", loaded.WheelSpeed, 2.5},
		{"wheel direction", loaded.WheelDirection, "inverted"},
		{"cursor image", loaded.CursorImage, ""},
		{"glow", loaded.Glow, 0},
		{"letter spacing", loaded.Font.LetterSpacing, 2.0},
		{"line spacing", loaded.Font.LineSpacing, 3.0},
		{"mcp enabled", loaded.MCPEnabled, false},
		{"mcp address", loaded.MCPAddress, "127.0.0.1:24531"},
		{"contrast", loaded.MinimumContrast, 7.0},
		{"padding x", loaded.Padding.X, 12.0},
		{"padding y", loaded.Padding.Y, 8.0},
		{"shell", loaded.Shell, `C:\msys64\usr\bin\bash.exe`},
		{"dir", loaded.Dir, `C:\src`},
		{"lang", loaded.Lang, "zh"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("the file holds %s %v, want %v", c.name, c.got, c.want)
		}
	}
	if len(loaded.Args) != 1 {
		t.Errorf("the file holds args %v", loaded.Args)
	}
	if loaded.Theme.Dark == "" || loaded.Theme.Light != "" {
		t.Errorf("the file holds themes %+v", loaded.Theme)
	}

	// About: the licence texts fold one at a time. The panel's trigger calls
	// these same callbacks.
	var boxes []ui.Collapsible
	for _, category := range a.settingsCategories(a.messages().Settings) {
		if category.ID != "about" {
			continue
		}
		for _, group := range category.Groups {
			if group.ID != "license-texts" {
				continue
			}
			for _, item := range group.Items {
				boxes = append(boxes, item.Content.(ui.Collapsible))
			}
		}
	}
	if len(boxes) < 2 {
		t.Fatalf("about has %d licence text boxes, want at least 2", len(boxes))
	}
	boxes[0].OnOpenChange(true)
	if !boxes[0].Open() {
		t.Fatal("the first licence box did not open")
	}
	boxes[1].OnOpenChange(true)
	if boxes[0].Open() || !boxes[1].Open() {
		t.Fatal("opening the second licence box did not close the first")
	}
	boxes[1].OnOpenChange(false)
	if boxes[0].Open() || boxes[1].Open() {
		t.Fatal("closing the licence box left one open")
	}
}

// TestShellArgsBindingSplitsFields drives the arguments field's own
// callback: the text field's words become the program's arguments.
// (nsgotest's Type does not send spaces, so the split itself is checked
// here rather than through keystrokes.)
func TestShellArgsBindingSplitsFields(t *testing.T) {
	a := New(Options{Config: config.Default()})
	m := a.messages().Settings
	for _, category := range a.settingsCategories(m) {
		if category.ID != "shell" {
			continue
		}
		for _, group := range category.Groups {
			for _, item := range group.Items {
				if item.ID != "args" {
					continue
				}
				input, ok := item.Control.(ui.Input)
				if !ok {
					t.Fatalf("the arguments control is %T", item.Control)
				}
				input.OnChange("--login -i")
				got := a.config().Args
				if len(got) != 2 || got[0] != "--login" || got[1] != "-i" {
					t.Fatalf("arguments = %v, want [--login -i]", got)
				}
				return
			}
		}
	}
	t.Fatal("no arguments field on the shell page")
}

func TestTerminalMouseOptions(t *testing.T) {
	a := New(Options{Config: config.Default()})
	a.cfg.RightClick = "ignore"
	tb := &tab{ref: &terminal.Ref{}}
	view, ok := a.terminalView(tb, nil).(terminal.View)
	if !ok || !view.CopyOnSelect || view.MiddleClickAction != terminal.MiddleClickPaste {
		t.Fatalf("default mouse options = %#v", view)
	}
	a.updateConfig(func(c *config.Config) {
		c.CopyOnSelect = false
		c.MiddleClick = "ignore"
	})
	view, ok = a.terminalView(tb, nil).(terminal.View)
	if !ok || view.CopyOnSelect || view.MiddleClickAction != terminal.MiddleClickIgnore {
		t.Fatalf("updated mouse options = %#v", view)
	}
}
