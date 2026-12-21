//go:build uipreview

package app

// Headless screenshots of the Gio UI. Run with:
//
//	go test -tags uipreview ./internal/app -run TestUIPreview -v
//
// They use the D3D11 headless backend from gioui.org/gpu/headless and never
// open a window.

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	gio "gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/mengzhuo/germ/internal/config"
	ui "github.com/mengzhuo/germ/internal/settingsui"
	"github.com/mengzhuo/germ/internal/terminal"
)

func previewTerminal(t *testing.T, data string) *terminal.Terminal {
	t.Helper()
	r, w := io.Pipe()
	term, err := terminal.New(terminal.Options{Conn: &gioTestConn{r, w}})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { term.Close() })
	term.Resize(120, 36)
	term.Feed([]byte(data))
	return term
}

func previewApp(t *testing.T, light bool) *App {
	t.Helper()
	cfg := config.Default()
	if light {
		cfg.Appearance = "light"
	} else {
		cfg.Appearance = "dark"
	}
	cfg.Theme.Name = ""
	a := New(Options{Config: cfg})
	a.tabs = []*tab{
		{term: previewTerminal(t, previewTerminalText()), title: "~/projects/germ"},
		{term: previewTerminal(t, ""), title: "构建日志"},
		{term: previewTerminal(t, ""), title: "vim — README.md"},
	}
	a.active = 0
	return a
}

func previewTerminalText() string {
	return "\x1b[38;2;125;180;255m~ / projects / germ\x1b[0m\r\n" +
		"\x1b[38;2;140;160;180m$\x1b[0m git status -sb\r\n" +
		"## gio-port...origin/gio-port [ahead 1]\r\n" +
		" \x1b[38;2;70;190;140mM\x1b[0m internal/app/gio_run.go\r\n" +
		" \x1b[38;2;235;190;90mA\x1b[0m internal/app/gio_theme.go\r\n" +
		"\x1b[38;2;140;160;180m$\x1b[0m go test ./internal/app\r\n" +
		"\x1b[38;2;70;190;140mok\x1b[0m  github.com/mengzhuo/germ/internal/app\t0.24s\r\n" +
		"\r\n" +
		"\x1b[38;2;140;160;180m$\x1b[0m █"
}

// preview256ColorText renders every 256-colour SGR index twice: first as a
// background block (48;5;N), then as foreground block glyphs (38;5;N).
// With the default 120x36 preview terminal this is 35 rows: header, 16
// background rows, header, 16 foreground rows and a one-line legend.
func preview256ColorText() string {
	b := fmt.Appendf(nil, "\x1b[2J\x1b[H\x1b[1mANSI 256-colour test - background SGR 48;5;N\x1b[0m\r\n")
	for i := range 256 {
		if i%16 == 0 {
			b = fmt.Appendf(b, "\x1b[38;2;140;160;180m%3d\x1b[0m ", i)
		}
		b = fmt.Appendf(b, "\x1b[48;5;%dm    \x1b[0m ", i)
		if i%16 == 15 {
			b = append(b, '\r', '\n')
		}
	}
	b = fmt.Appendf(b, "\x1b[1mANSI 256-colour test - foreground SGR 38;5;N\x1b[0m\r\n")
	for i := range 256 {
		if i%16 == 0 {
			b = fmt.Appendf(b, "\x1b[38;2;140;160;180m%3d\x1b[0m ", i)
		}
		b = fmt.Appendf(b, "\x1b[38;5;%dm████\x1b[0m ", i)
		if i%16 == 15 {
			b = append(b, '\r', '\n')
		}
	}
	b = fmt.Appendf(b, "\x1b[38;2;140;160;180m0-15 theme | 16-231 cube | 232-255 grayscale\x1b[0m")
	return string(b)
}

func previewState(t *testing.T, w, h int, light bool) (*gioState, *input.Router, *headless.Window) {
	t.Helper()
	a := previewApp(t, light)
	st := &gioState{a: a, th: material.NewTheme()}
	st.th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gioFontFaces()))
	st.filters = gioKeyFilters(&st.keyTag)
	r := new(input.Router)
	hw, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(hw.Release)
	return st, r, hw
}

func previewFrames(t *testing.T, st *gioState, r *input.Router, hw *headless.Window, w, h, n int, now time.Time) {
	t.Helper()
	for i := 0; i < n; i++ {
		fe := gio.FrameEvent{
			Now:    now.Add(time.Duration(i) * 16 * time.Millisecond),
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Size:   image.Pt(w, h),
			Source: r.Source(),
			Frame: func(ops *op.Ops) {
				r.Frame(ops)
				if err := hw.Frame(ops); err != nil {
					t.Fatal(err)
				}
			},
		}
		st.frame(fe)
	}
}

func previewPNG(t *testing.T, hw *headless.Window, name string) {
	t.Helper()
	img := image.NewRGBA(image.Rectangle{Max: hw.Size()})
	if err := hw.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("GERM_UI_PREVIEW_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", ".tmp", "ui-preview")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}

func TestUIPreview(t *testing.T) {
	if os.Getenv("GERM_UI_PREVIEW") == "" {
		t.Skip("set GERM_UI_PREVIEW=1")
	}
	const w, h = 1180, 760
	st, r, hw := previewState(t, w, h, false)
	previewFrames(t, st, r, hw, w, h, 4, time.Unix(1000, 0))
	previewPNG(t, hw, "terminal-dark.png")

	// Settings dialog, general page.
	st.openGioSettings()
	previewFrames(t, st, r, hw, w, h, 3, time.Unix(1000, 2))
	previewPNG(t, hw, "settings-general.png")
	for i := range st.settings.cats {
		st.settings.category = i
		st.settings.scroll = 0
		previewFrames(t, st, r, hw, w, h, 2, time.Unix(1000, 3))
		previewPNG(t, hw, fmt.Sprintf("category-%s.png", st.settings.cats[i].ID))
	}
	for i := range st.settings.cats {
		if st.settings.cats[i].ID == "terminal" {
			st.settings.category = i
			st.settings.scroll = 560
			previewFrames(t, st, r, hw, w, h, 2, time.Unix(1000, 4))
			previewPNG(t, hw, "settings-terminal-scrolled.png")
			st.settings.scroll = 0
		}
	}
	for i := range st.settings.cats {
		if st.settings.cats[i].ID == "about" {
			st.settings.category = i
			st.settings.expanded[st.settings.cats[i].ID+"\x00text-mit"] = true
			st.settings.scroll = 760
			previewFrames(t, st, r, hw, w, h, 2, time.Unix(1000, 4))
			previewPNG(t, hw, "license-expanded.png")
			st.settings.expanded = map[string]bool{}
			st.settings.scroll = 0
		}
	}
	colorsCat := -1
	for i := range st.settings.cats {
		if st.settings.cats[i].ID == "terminal" {
			colorsCat = i
		}
	}
	st.settings.category = colorsCat
	st.settings.scroll = 0
	previewFrames(t, st, r, hw, w, h, 3, time.Unix(1000, 4))
	previewPNG(t, hw, "settings-terminal-colors.png")
	st.openGioColorEdit(st.settings, 4)
	previewFrames(t, st, r, hw, w, h, 2, time.Unix(1000, 5))
	previewPNG(t, hw, "palette-editor.png")
	st.settings.colorEdit = nil
	for gi := range st.settings.cats[colorsCat].Groups {
		for _, it := range st.settings.cats[colorsCat].Groups[gi].Items {
			if _, ok := it.Control.(ui.Select[string]); ok && it.ID == "light" {
				key := st.settings.cats[colorsCat].ID + "\x00" + it.ID
				st.settingClick(key).Click() // opens the anchored dropdown on the next frame
			}
		}
	}
	previewFrames(t, st, r, hw, w, h, 3, time.Unix(1000, 6))
	previewPNG(t, hw, "settings-picker.png")
	st.settings.picker = nil
	st.settings.search.SetText("theme")
	st.settings.query = "theme"
	previewFrames(t, st, r, hw, w, h, 3, time.Unix(1000, 7))
	previewPNG(t, hw, "settings-search.png")
	st.settings.search.SetText("")
	st.settings.query = ""
	st.settings = nil

	// Context menu over the terminal.
	st.openGioMenu()
	st.menuX, st.menuY = 340, 210
	previewFrames(t, st, r, hw, w, h, 3, time.Unix(1000, 8))
	previewPNG(t, hw, "context-menu.png")
	st.menuOpen = false

	// Empty state after the last tab closes.
	st.a.mu.Lock()
	st.a.tabs = nil
	st.a.active = -1
	st.a.mu.Unlock()
	previewFrames(t, st, r, hw, w, h, 3, time.Unix(1000, 9))
	previewPNG(t, hw, "empty-state.png")

	// Light appearance.
	lst, lr, lhw := previewState(t, w, h, true)
	previewFrames(t, lst, lr, lhw, w, h, 4, time.Unix(1000, 10))
	previewPNG(t, lhw, "terminal-light.png")
	lst.openGioSettings()
	previewFrames(t, lst, lr, lhw, w, h, 3, time.Unix(1000, 12))
	previewPNG(t, lhw, "settings-light.png")

	// Dedicated 256-colour terminal output test: all 256 palette indexes,
	// first as background blocks, then as foreground blocks. This is separate
	// from the ordinary terminal fixture above so that its screenshots stay intact.
	cst, cr, chw := previewState(t, w, h, false)
	cst.activeTerminal().Feed([]byte(preview256ColorText()))
	previewFrames(t, cst, cr, chw, w, h, 4, time.Unix(1000, 14))
	previewPNG(t, chw, "terminal-256-colors.png")
}
