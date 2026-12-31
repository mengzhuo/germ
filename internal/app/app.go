// Package app is Germ's window: a strip of session tabs over the terminal
// of the active one.
//
// A session is a govt-emulated terminal running a real shell in a Windows
// pseudo-console. The window and its chrome are Gio; the local terminal
// package wraps govt and the ConPTY process, so Germ builds with CGO_ENABLED=0.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
	"github.com/mengzhuo/germ/internal/shell"
	"github.com/mengzhuo/germ/internal/terminal"
)

// Options configure an App.
type Options struct {
	// Version is the release name the About page shows; empty says dev.
	Version string
	// Homepage is the project's site the About page shows; empty hides it.
	Homepage string
	// Config is the user's settings.
	Config config.Config
	// ConfigPath is where the settings panel's changes are saved; empty
	// keeps changes to the run.
	ConfigPath string
	// Shell is what a session runs.
	Shell shell.Shell
	// Dir is the directory a session starts in.
	Dir string
	// Env is added to every session's environment before Shell.Env.
	Env []string
	// Open makes a session; nil runs the terminal package's. Tests supply
	// their own, so the window's behavior can be checked without a window
	// or a process.
	Open func(terminal.Options) (Session, error)
}

// Session is a running program and the terminal that shows it: a
// *terminal.Terminal in the app, and something standing in for it in tests.
type Session interface {
	Send([]byte) bool
	Text() string
	Dir() string
	Title() string
	Close() error
}

// App is Germ: the sessions it runs and the window that shows them.
type App struct {
	opts Options

	mu     sync.Mutex
	tabs   []*tab
	active int
	closed bool
	cfg    config.Config

	// saveMu serializes disk writes; version numbers stop an older snapshot
	// from overwriting a newer one when two edits save concurrently.
	saveMu        sync.Mutex
	configVersion uint64
	savedVersion  uint64

	// lightTheme and darkTheme are the terminal colours the settings name,
	// loaded once per change: loading one parses a palette.
	lightTheme, darkTheme *terminal.Theme
	// themeErr is the first theme name that did not load, for the report.
	themeErr error
	msgs     messages.Messages

	fontSource func() []fontFamily
	fontsOnce  sync.Once
	fontList   []fontFamily

	// wantSettings is set by remote control (MCP settings_open) and read
	// on the Gio window's goroutine.
	wantSettings atomic.Bool

	// clipCh carries program OSC 52 writes to the Gio frame loop, which owns the
	// system clipboard. It is bounded so a program cannot pile up writes.
	clipCh chan string
}

// tab is one session.
type tab struct {
	term  Session
	title string
	// exited records that the program ended, so the tab can say so.
	exited bool
}

// New makes an App running opts.Shell.
func New(opts Options) *App {
	a := &App{opts: opts, active: -1, cfg: opts.Config, msgs: messages.For(opts.Config.Lang), clipCh: make(chan string, 16)}
	a.lightTheme, a.darkTheme, a.themeErr = themes(opts.Config)
	return a
}

// version is the release name the About page shows.
func (a *App) version() string {
	if a.opts.Version == "" {
		return "dev"
	}
	return a.opts.Version
}

// ThemeError reports a configured theme that did not load, which the caller
// shows once at startup.
func (a *App) ThemeError() error { return a.themeErr }

// Open starts a session and shows it.
func (a *App) Open() {
	if err := a.open(); err != nil {
		fmt.Fprintf(os.Stderr, "germ: %v\n", err)
	}
}

// OpenSession starts a session and returns its index, or an error when it
// could not be created. The index is chosen while holding the tab lock, so a
// controller can never be handed another session's tab by mistake.
func (a *App) OpenSession() (int, error) { return a.openIndexed() }

// open starts a session and makes it the active one.
func (a *App) open() error {
	_, err := a.openIndexed()
	return err
}

func (a *App) openIndexed() (int, error) {
	a.mu.Lock()
	closed := a.closed
	a.mu.Unlock()
	if closed {
		return -1, nil
	}

	create := a.opts.Open
	if create == nil {
		create = func(o terminal.Options) (Session, error) { return terminal.New(o) }
	}
	cfg := a.config()
	sh := a.opts.Shell
	if cfg.Shell != "" {
		if resolved, ok := shell.For(cfg.Shell); ok {
			sh = resolved
		}
	}
	if len(cfg.Args) > 0 {
		sh.Args = append([]string(nil), cfg.Args...)
	}
	dir := a.opts.Dir
	if cfg.Dir != "" {
		dir = cfg.Dir
	}
	tb := &tab{}
	term, err := create(terminal.Options{
		Command:          append([]string{sh.Path}, sh.Args...),
		Dir:              dir,
		Env:              a.envFor(sh),
		ScrollbackRows:   cfg.Scrollback,
		Cursor:           cursor(cfg.Cursor),
		CursorBlink:      cfg.CursorBlink,
		OnTitle:          func(title string) { a.setTitle(tb, title) },
		OnExit:           func(int) { a.setExited(tb) },
		OnClipboardWrite: func(text string, primary bool) bool { return a.writeClipboard(text) },
	})
	if err != nil {
		return -1, err
	}
	tb.term = term

	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		term.Close()
		return -1, nil
	}
	a.tabs = append(a.tabs, tb)
	a.active = len(a.tabs) - 1
	index := a.active
	a.mu.Unlock()
	return index, nil
}

// CloseActive ends the active session and shows its neighbour.
func (a *App) CloseActive() {
	a.mu.Lock()
	index := a.active
	a.mu.Unlock()
	if index < 0 {
		return
	}
	if err := a.closeAt(index); err != nil {
		fmt.Fprintf(os.Stderr, "germ: %v\n", err)
	}
}

// Activate shows the session at index.
func (a *App) Activate(index int) {
	a.mu.Lock()
	if index < 0 || index >= len(a.tabs) || index == a.active {
		a.mu.Unlock()
		return
	}
	a.active = index
	a.mu.Unlock()
}

// Cycle moves the active session by delta, wrapping around.
func (a *App) Cycle(delta int) {
	a.mu.Lock()
	n := len(a.tabs)
	if n < 2 {
		a.mu.Unlock()
		return
	}
	a.active = ((a.active+delta)%n + n) % n
	a.mu.Unlock()
}

// Close ends every session. The window calls it as it goes away.
func (a *App) Close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	tabs := a.tabs
	a.tabs = nil
	a.active = -1
	a.mu.Unlock()

	for _, tb := range tabs {
		tb.term.Close()
	}
}

// closeAt closes exactly index and preserves the active session when an
// earlier inactive tab disappears. Closing the active tab selects its neighbour.
func (a *App) closeAt(index int) error {
	a.mu.Lock()
	if index < 0 || index >= len(a.tabs) {
		a.mu.Unlock()
		return fmt.Errorf("no session %d", index)
	}
	tb := a.tabs[index]
	copy(a.tabs[index:], a.tabs[index+1:])
	a.tabs[len(a.tabs)-1] = nil
	a.tabs = a.tabs[:len(a.tabs)-1]
	switch {
	case len(a.tabs) == 0:
		a.active = -1
	case index < a.active:
		a.active--
	case index == a.active && a.active >= len(a.tabs):
		a.active = len(a.tabs) - 1
	}
	a.mu.Unlock()
	return tb.term.Close()
}

// envFor is the environment every session gets: the app's additions, then the
// shell's own. It is used for both the startup shell and a configured one.
func (a *App) envFor(sh shell.Shell) []string {
	env := a.env()
	if sh.Path != a.opts.Shell.Path {
		env = append(env, sh.Env...)
	}
	return env
}

// env is the environment every session gets: the app's additions, then the
// shell's own.
func (a *App) env() []string {
	env := append([]string{}, a.opts.Env...)
	return append(env, a.opts.Shell.Env...)
}

// setTitle records the title a program set.
func (a *App) setTitle(tb *tab, title string) {
	a.mu.Lock()
	if tb.title == title {
		a.mu.Unlock()
		return
	}
	tb.title = title
	a.mu.Unlock()
}

// setExited records that a session's program ended.
func (a *App) setExited(tb *tab) {
	a.mu.Lock()
	if tb.exited {
		a.mu.Unlock()
		return
	}
	tb.exited = true
	a.mu.Unlock()
}

// tabView is what the strip draws for a session.
type tabView struct {
	title  string
	name   string
	exited bool
}

// label is the tab's text: its title, else its shell's name. A program
// that titles its window with a path, as a shell does with its working
// directory, is shown by the last element, which fits a tab.
func (t tabView) label(index int) string {
	title := t.fullLabel(index)
	if base, ok := lastPathElement(strings.TrimSpace(t.title)); ok {
		title = base + " — " + t.name
	}
	if runes := []rune(title); len(runes) > 28 {
		title = string(runes[:27]) + "…"
	}
	return title
}

// fullLabel is the tab's text without shortening, for assistive technology.
func (t tabView) fullLabel(index int) string {
	title := strings.TrimSpace(t.title)
	if title == "" {
		title = t.name
	}
	if title == "" {
		title = fmt.Sprintf("Session %d", index+1)
	}
	if t.exited {
		title += " (exited)"
	}
	return title
}

// lastPathElement returns the last element of a title that is a path: a
// shell reports its working directory in OSC 7 and often in its title too.
func lastPathElement(title string) (string, bool) {
	if title == "" {
		return "", false
	}
	sep := string(filepath.Separator)
	isPath := filepath.IsAbs(title) || strings.HasPrefix(title, "/") ||
		(len(title) > 2 && title[1] == ':' && (title[2] == sep[0] || title[2] == '/'))
	if !isPath {
		return "", false
	}
	trimmed := strings.TrimRight(title, "/"+sep)
	if trimmed == "" {
		return title, true
	}
	base := filepath.Base(trimmed)
	if base == "" || base == "." || base == trimmed {
		return trimmed, true
	}
	return base, true
}

// snapshot copies the tabs for rendering, with their shell name.
func (a *App) snapshot() ([]tabView, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]tabView, len(a.tabs))
	for i, tb := range a.tabs {
		out[i] = tabView{title: tb.title, name: a.opts.Shell.Name, exited: tb.exited}
	}
	return out, a.active
}

// OpenSettings asks the Gio window to show its settings dialog. Remote
// control runs on another goroutine, so the request is a flag the frame
// loop consumes.
func (a *App) OpenSettings() { a.wantSettings.Store(true) }
