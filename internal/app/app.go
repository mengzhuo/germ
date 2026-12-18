// Package app is Germ's window: a strip of session tabs over the terminal
// of the active one.
//
// A session is a govt-emulated terminal running a real shell in a Windows
// pseudo-console. NSGo provides the window and terminal component, and govt
// emulates the terminal in pure Go, so Germ builds with CGO_ENABLED=0.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
	"github.com/mengzhuo/germ/internal/shell"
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

	mu      sync.Mutex
	tabs    []*tab
	active  int
	closed  bool
	started bool
	// cfg is the settings in effect: opts.Config as the settings panel's
	// changes leave it. New sessions and rebuilt views read it.
	cfg config.Config

	// lightTheme and darkTheme are the colors the settings name, loaded
	// once per change: loading one parses a palette.
	lightTheme, darkTheme *terminal.Theme
	// themeErr is the first theme name that did not load, for the report.
	themeErr error
	msgs     messages.Messages

	rev *core.Signal[int]
	// bodyRev rebuilds the active session view, unlike rev which also redraws
	// the tab strip; a title or exit notice must not rebuild the terminal.
	bodyRev *core.Signal[int]
	// menuOpen survives terminal redraws, whose body rebuilds the menu node.
	menuOpen *core.Signal[bool]
	// menuOrigin is the current radial menu's requested click center in surface points.
	menuOrigin core.Point
	// menuMods is the modifiers of the click that asked for the menu: a
	// program that captures the mouse keeps the click unless Shift asks.
	menuMods core.Modifiers
	cx       *core.Scope
	// cfgRev tells the panel's controls their value changed; langRev
	// rebuilds its words. Neither rebuilds the dialog itself: a session's
	// title change must not remount an open popup.
	cfgRev, langRev *core.Signal[int]
	// settingsOpen, settingsCategory and settingsQuery are the settings
	// panel's state, built by Root with its scope.
	settingsOpen     *core.Signal[bool]
	settingsCategory *core.Signal[string]
	settingsQuery    *core.Signal[string]
	// licenseOpen is the About page's open licence box, -1 for none.
	licenseOpen *core.Signal[int]
	// cursorImg is the last decoded image cursor.
	cursorImg cursorImageCache

	fontSource func() []fontFamily
	fontsOnce  sync.Once
	fontList   []fontFamily
}

// tab is one session.
type tab struct {
	term  Session
	ref   *terminal.Ref
	title string
	// exited records that the program ended, so the tab can say so.
	exited bool
}

// New makes an App running opts.Shell.
func New(opts Options) *App {
	a := &App{opts: opts, active: -1, cfg: opts.Config, msgs: messages.For(opts.Config.Lang)}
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

// Root builds the window: the tab strip, then the active session, with
// the settings panel over both.
func (a *App) Root(cx *core.Scope) core.Node {
	a.rev = core.NewSignal(cx, 0)
	a.bodyRev = core.NewSignal(cx, 0)
	a.menuOpen = core.NewSignal(cx, false)
	a.cx = cx
	a.cfgRev = core.NewSignal(cx, 0)
	a.langRev = core.NewSignal(cx, 0)
	a.settingsOpen = core.NewSignal(cx, false)
	a.settingsCategory = core.NewSignal(cx, "")
	a.settingsQuery = core.NewSignal(cx, "")
	a.licenseOpen = core.NewSignal(cx, -1)
	if ap, ok := appearance(a.config().Appearance); ok {
		cx.SetAppearance(ap)
	}
	a.bindKeys(cx)
	// The window opens with a session already running. NSGo may build the
	// root more than once, so only the first build starts one.
	a.mu.Lock()
	first := !a.started
	a.started = true
	a.mu.Unlock()
	if first {
		if err := a.open(); err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
		}
	}
	cx.Cleanup(a.Close)

	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{
			Direction:  core.Column,
			Width:      core.Pct(100),
			Height:     core.Pct(100),
			Background: cx.Palette().Background,
			Color:      colors.Text(),
		},
		Children: []core.Node{
			core.Dynamic(configureTitleBar),
			core.Dynamic(a.tabStrip),
			core.View{
				Style:    core.Style{Direction: core.Column, Width: core.Pct(100), FlexGrow: 1, FlexShrink: core.Shrink(1)},
				Children: []core.Node{core.Dynamic(a.body)},
			},
			core.Dynamic(a.settingsOverlay),
		},
	}
}

// menuIsOpen reports the context menu's state; before Root there is no menu.
func (a *App) menuIsOpen() bool {
	return a.menuOpen != nil && a.menuOpen.Get()
}

// setMenuOpen changes the context menu on the root's UI scope.
func (a *App) setMenuOpen(open bool) {
	if a.menuOpen == nil {
		return
	}
	wasOpen := a.menuOpen.GetUntracked()
	a.menuOpen.Set(open)
	if open || !wasOpen || a.cx == nil {
		return
	}
	// A radial overlay owns focus until its scope is gone. Return it after
	// that removal, rather than trying to focus through the modal overlay.
	a.cx.Post(func() {
		a.mu.Lock()
		var ref *terminal.Ref
		if a.active >= 0 && a.active < len(a.tabs) {
			ref = a.tabs[a.active].ref
		}
		a.mu.Unlock()
		if ref != nil {
			ref.Focus()
		}
	})
}

func (a *App) setMenuOrigin(point core.Point) {
	a.mu.Lock()
	a.menuOrigin = point
	a.mu.Unlock()
}

// setMenuModifiers records the modifiers of the click that asked for the menu.
func (a *App) setMenuModifiers(mods core.Modifiers) {
	a.mu.Lock()
	a.menuMods = mods
	a.mu.Unlock()
}

// currentMenuModifiers is the last asking click's modifiers.
func (a *App) currentMenuModifiers() core.Modifiers {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.menuMods
}

// mouseCaptured reports whether the session's program captures the mouse, so a
// secondary click belongs to it.
func (a *App) mouseCaptured(tb *tab) bool {
	return tb != nil && tb.ref != nil && tb.ref.MouseCaptured()
}

// menuAllowed reports whether the window's menu may take a secondary click: a
// program that captures the mouse owns it, and Shift asks for the menu instead,
// as terminals have always done.
func (a *App) menuAllowed(tb *tab, mods core.Modifiers) bool {
	return menuAllowedFor(a.mouseCaptured(tb), mods)
}

// menuAllowedFor decides a secondary click's owner: a program that captures
// the mouse keeps it, and Shift asks for the window's menu instead.
func menuAllowedFor(captured bool, mods core.Modifiers) bool {
	return !captured || mods.Shift
}

func (a *App) currentMenuOrigin() core.Point {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.menuOrigin
}

// bindKeys installs the window's shortcuts. A terminal's own keys, such as
// copy and paste, belong to its view.
func (a *App) bindKeys(cx *core.Scope) {
	cx.OnKey("ctrl+shift+t", a.Open)
	cx.OnKey("ctrl+shift+w", a.CloseActive)
	cx.OnKey("ctrl+tab", func() { a.Cycle(1) })
	cx.OnKey("ctrl+shift+tab", func() { a.Cycle(-1) })
	for i := 1; i <= 9; i++ {
		i := i
		cx.OnKey(fmt.Sprintf("ctrl+%d", i), func() { a.Activate(i - 1) })
	}
	cx.OnKey("ctrl+,", a.OpenSettings)
}

// body shows the active session, or what to do when there is none.
func (a *App) body(cx *core.Scope) core.Node {
	a.bodyRev.Get()
	a.mu.Lock()
	var tb *tab
	if a.active >= 0 && a.active < len(a.tabs) {
		tb = a.tabs[a.active]
	}
	a.mu.Unlock()

	// Only the real session has a view; a test's stands for one.
	var term *terminal.Terminal
	if tb != nil {
		term, _ = tb.term.(*terminal.Terminal)
	}
	if term == nil {
		return a.emptyState()
	}
	return a.terminalView(tb, term)
}

// emptyState is the window with no session in it.
func (a *App) emptyState() core.Node {
	m := a.messages()
	return core.View{
		Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12},
		Children: []core.Node{
			core.Text{Content: m.NoSessions, Style: core.Style{FontSize: 15}},
			ui.Button{Text: m.NewSession, OnPress: a.Open, TestID: "new-session"},
		},
	}
}

// terminalView is the session's view with the typeface, colors, padding and
// secondary click the settings ask for.
func (a *App) terminalView(tb *tab, term *terminal.Terminal) core.Node {
	cfg := a.config()
	view := terminal.View{
		Terminal: term,
		Ref:      tb.ref,
		// Focus only as the view mounts. Reading menuOpen here would rebuild
		// the view and revoke its asynchronous paste on every menu toggle.
		AutoFocus:       true,
		Font:            font(cfg.Font),
		LetterSpacing:   core.Points(cfg.Font.LetterSpacing),
		LineSpacing:     core.Points(cfg.Font.LineSpacing),
		Theme:           a.lightTheme,
		DarkTheme:       a.darkTheme,
		Padding:         padding(cfg.Padding),
		MinimumContrast: cfg.MinimumContrast,
		Glow:            float32(cfg.Glow) / 100,
		RedrawRate:      cfg.RedrawRate,
		HideIndicator:   cfg.HideScrollbar,
		CopyOnSelect:    cfg.CopyOnSelect,
		// OSC 52 lets tmux, vim and remote programs copy through Germ.
		AllowClipboardWrite: cfg.ClipboardWrite,
		MiddleClickAction:   middleClick(cfg.MiddleClick),
		WheelSpeed:          wheelSpeed(cfg.WheelSpeed),
		WheelInvert:         wheelInvert(cfg.WheelDirection),
		CursorImage:         a.cursorImage(cfg.CursorImage),
		// Germ is a desktop window: the touch key bar belongs to phones.
		NoKeyBar: true,
		Style:    core.Style{Width: core.Pct(100), FlexGrow: 1, FlexShrink: core.Shrink(1)},
		Keybinds: []terminal.Keybind{
			{Key: "ctrl+shift+c", Action: terminal.CopyToClipboard},
			{Key: "ctrl+shift+v", Action: terminal.PasteFromClipboard},
			// Git Bash and MinTTY habits, and what Windows users reach for.
			{Key: "ctrl+insert", Action: terminal.CopyToClipboard},
			{Key: "shift+insert", Action: terminal.PasteFromClipboard},
		},
		TestID: "terminal",
	}
	// With "menu", Germ shows its own menu, which carries the session's
	// actions too, so the view leaves the click alone.
	if cfg.RightClick == "menu" || cfg.RightClick == "" {
		view.RightClickAction = terminal.RightClickIgnore
		view.Style = core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
		return a.menu(tb, view)
	}
	view.RightClickAction = rightClick(cfg.RightClick)
	return view
}

// Open starts a session, shows it and asks for a frame.
func (a *App) Open() {
	if err := a.open(); err != nil {
		fmt.Fprintf(os.Stderr, "germ: %v\n", err)
	}
	a.notify()
}

// open starts a session and makes it the active one.
func (a *App) open() error {
	a.mu.Lock()
	closed := a.closed
	a.mu.Unlock()
	if closed {
		return nil
	}

	create := a.opts.Open
	if create == nil {
		create = func(o terminal.Options) (Session, error) { return terminal.New(o) }
	}
	cfg := a.config()
	tb := &tab{ref: &terminal.Ref{}}
	term, err := create(terminal.Options{
		Command:        append([]string{a.opts.Shell.Path}, a.opts.Shell.Args...),
		Dir:            a.opts.Dir,
		Env:            a.env(),
		ScrollbackRows: cfg.Scrollback,
		Cursor:         cursor(cfg.Cursor),
		CursorBlink:    cfg.CursorBlink,
		OnTitle:        func(title string) { a.setTitle(tb, title) },
		OnExit:         func(int) { a.setExited(tb) },
	})
	if err != nil {
		return err
	}
	tb.term = term

	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		term.Close()
		return nil
	}
	a.tabs = append(a.tabs, tb)
	a.active = len(a.tabs) - 1
	a.mu.Unlock()
	a.setMenuOpen(false)
	return nil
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
	a.setMenuOpen(false)
	a.notify()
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
	a.setMenuOpen(false)
	a.notify()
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

	a.setMenuOpen(false)
	for _, tb := range tabs {
		tb.term.Close()
	}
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
	a.notifyTabs()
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
	a.notifyTabs()
}

// notify asks the engine for a frame after a change made on another
// goroutine. The tab strip and the session view both redraw.
func (a *App) notify() { a.notifyView(true) }

// notifyTabs redraws the tab strip alone: a session title or exit notice
// must not rebuild the terminal view and lose its canvas buffers.
func (a *App) notifyTabs() { a.notifyView(false) }

func (a *App) notifyView(rebuildBody bool) {
	a.mu.Lock()
	cx, rev, bodyRev := a.cx, a.rev, a.bodyRev
	a.mu.Unlock()
	if cx == nil || rev == nil {
		return
	}
	cx.Post(func() {
		rev.Update(func(n int) int { return n + 1 })
		if rebuildBody && bodyRev != nil {
			bodyRev.Update(func(n int) int { return n + 1 })
		}
	})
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
