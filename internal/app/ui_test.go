package app

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/shell"
)

// uiShell is a program every Windows machine has, for a test that needs a
// real terminal view behind the menu.
func uiShell(t *testing.T) shell.Shell {
	t.Helper()
	for _, name := range []string{"cmd.exe", "powershell.exe", "sh"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		args := []string{"/K"}
		if name == "sh" {
			args = nil
		}
		return shell.Shell{Name: name, Kind: shell.KindCmd, Path: path, Args: args}
	}
	t.Skip("no shell to run")
	return shell.Shell{}
}

func testContextMenuLifecycle(t *testing.T, style string) {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	cfg := config.Default()
	cfg.MenuStyle = style
	cfg.MenuItems = config.AllMenuItems()
	a := New(Options{Config: cfg, Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root,
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(1200, 800))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.RightClick("id:terminal")
	for _, id := range config.AllMenuItems() {
		app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-" + id) })
	}
	if style == config.MenuStyleRadial {
		app.Find("id:germ-menu-close")
	} else if app.Exists("id:germ-menu-canvas") {
		t.Fatal("list style gained a radial canvas")
	}

	app.Post(func() {
		a.mu.Lock()
		tb := a.tabs[a.active]
		a.mu.Unlock()
		a.setTitle(tb, "menu lifecycle probe")
		a.setExited(tb)
		a.notify() // Output-style redraw without closing the menu.
	})
	app.Settle()
	app.Find("id:germ-menu-new-tab")
	if !a.menuIsOpen() {
		t.Fatal("terminal title/output/exit refresh closed the menu")
	}

	app.Key("Escape")
	app.WaitForGone("id:germ-menu-new-tab", 2*time.Second)
	app.RightClick("id:terminal")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:germ-menu-new-tab") })
	app.Press("id:germ-menu-new-tab")
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:tab-1") })
	app.WaitForGone("id:germ-menu-new-tab", 2*time.Second)
	if a.menuIsOpen() {
		t.Fatal("choosing new tab left the menu open")
	}
}

// TestContextMenuOpensAndActs exercises both presentations without a window.
func TestContextMenuOpensAndActs(t *testing.T) {
	for _, style := range []string{config.MenuStyleList, config.MenuStyleRadial} {
		t.Run(style, func(t *testing.T) { testContextMenuLifecycle(t, style) })
	}
}

func TestTerminalTracksSurfaceResize(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	a := New(Options{Config: config.Default(), Shell: uiShell(t), Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root,
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(1000, 700))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	app.Settle()
	a.mu.Lock()
	term, _ := a.tabs[a.active].term.(*terminal.Terminal)
	a.mu.Unlock()
	if term == nil {
		t.Fatal("the active session has no real terminal")
	}
	beforeFrame := app.Find("id:terminal").Frame.Size
	beforeCols, beforeRows := term.Size()

	app.Resize(1400, 1000)
	afterFrame := app.Find("id:terminal").Frame.Size
	afterCols, afterRows := term.Size()
	if afterFrame.Width <= beforeFrame.Width || afterFrame.Height <= beforeFrame.Height {
		t.Fatalf("terminal frame stayed at %+v after the surface grew from %+v", afterFrame, beforeFrame)
	}
	if afterCols <= beforeCols || afterRows <= beforeRows {
		t.Fatalf("terminal grid stayed at %d×%d after its frame grew from %+v to %+v; got %d×%d",
			beforeCols, beforeRows, beforeFrame, afterFrame, afterCols, afterRows)
	}

	// Check the console itself, not only the emulator's bookkeeping.
	term.Send([]byte("mode con\r"))
	consoleSize := func(text string) (cols, rows int) {
		for _, line := range strings.Split(text, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			value, err := strconv.Atoi(fields[len(fields)-1])
			if err != nil {
				continue
			}
			switch strings.ToLower(fields[0]) {
			case "columns:":
				cols = value
			case "lines:":
				rows = value
			}
		}
		return cols, rows
	}
	app.WaitUntil(5*time.Second, func() bool {
		cols, rows := consoleSize(term.Text())
		return cols == afterCols && rows == afterRows
	})
	if cols, rows := consoleSize(term.Text()); cols != afterCols || rows != afterRows {
		t.Fatalf("ConPTY reports %d×%d, while the resized terminal is %d×%d", cols, rows, afterCols, afterRows)
	}
}

func TestBashReportsSurfaceResize(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	var sh shell.Shell
	for _, candidate := range shell.Lookup() {
		if candidate.Kind == shell.KindBash && strings.Contains(candidate.Name, "MSYS2") {
			sh = candidate
			break
		}
	}
	if sh.Path == "" {
		t.Skip("MSYS2 bash is not installed")
	}
	if !sh.StartsOK(shell.ProbeTimeout) {
		t.Skipf("%s does not start under this token", sh.Name)
	}
	a := New(Options{Config: config.Default(), Shell: sh, Dir: "."})
	t.Cleanup(a.Close)
	app := nsgotest.Start(t, a.Root,
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(1000, 700))
	app.WaitUntil(15*time.Second, func() bool { return app.Exists("id:terminal") })
	a.mu.Lock()
	term, _ := a.tabs[a.active].term.(*terminal.Terminal)
	a.mu.Unlock()
	if term == nil {
		t.Fatal("the active session has no real terminal")
	}
	app.WaitUntil(15*time.Second, func() bool { return strings.Contains(term.Text(), "UCRT64") })

	sttySize := func(text string) (cols, rows int) {
		for _, line := range strings.Split(text, "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 {
				continue
			}
			r, errRows := strconv.Atoi(fields[0])
			c, errCols := strconv.Atoi(fields[1])
			if errRows == nil && errCols == nil && r > 0 && c > 0 {
				cols, rows = c, r
			}
		}
		return cols, rows
	}
	waitForSize := func(wantCols, wantRows int) (cols, rows int) {
		deadline := time.Now().Add(5 * time.Second)
		for {
			cols, rows = sttySize(term.Text())
			if cols == wantCols && rows == wantRows || time.Now().After(deadline) {
				return cols, rows
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	lastOutput := func() string {
		output := term.Text()
		if len(output) > 2000 {
			output = output[len(output)-2000:]
		}
		return output
	}

	// Start stty before resizing and send no further input. The assertion then
	// measures ConPTY directly rather than Readline's post-resize input handling.
	initialCols, initialRows := term.Size()
	term.Send([]byte("while true; do stty size; sleep 0.05; done\r"))
	if cols, rows := waitForSize(initialCols, initialRows); cols != initialCols || rows != initialRows {
		t.Fatalf("stty did not become ready at the initial %d×%d: got %d×%d; output: %q",
			initialCols, initialRows, cols, rows, lastOutput())
	}

	app.Resize(1400, 1000)
	wantCols, wantRows := term.Size()
	if cols, rows := waitForSize(wantCols, wantRows); cols != wantCols || rows != wantRows {
		t.Fatalf("stty reports %d rows, %d columns after resize; terminal is %d×%d; output: %q",
			rows, cols, wantCols, wantRows, lastOutput())
	}
}
