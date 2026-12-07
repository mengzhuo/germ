//go:build windows && nsgotest

package windows

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func germReportedSttySize(text string) (cols, rows int) {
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

func germWaitSttySize(term *terminal.Terminal, wantCols, wantRows int) (cols, rows int) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		cols, rows = germReportedSttySize(term.Text())
		if cols == wantCols && rows == wantRows || time.Now().After(deadline) {
			return cols, rows
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestGermWindowsResizeUpdatesBash drives the real WM_SIZE path through a
// main window that stays hidden. The windowless nsgotest backend calls
// Tree.Resize directly and cannot cover this platform boundary.
func TestGermWindowsResizeUpdatesBash(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	var bash string
	for _, root := range []string{os.Getenv("MSYS2_ROOT"), `C:\msys64`, `C:\tools\msys64`} {
		if root == "" {
			continue
		}
		candidate := filepath.Join(root, "usr", "bin", "bash.exe")
		if _, err := os.Stat(candidate); err == nil {
			bash = candidate
			break
		}
	}
	if bash == "" {
		t.Skip("MSYS2 bash is not installed in a standard location")
	}
	term, err := terminal.New(terminal.Options{
		Command: []string{bash, "--login", "-i"},
		Dir:     ".",
		Env:     []string{"CHERE_INVOKING=1", "MSYSTEM=UCRT64", "TERM_PROGRAM=germ"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })

	test := &testOpen{ready: make(chan *window, 1), windows: map[uint32]*window{}}
	test.options.Size = driver.Size{Width: 1000, Height: 700}
	go func() {
		runtime.LockOSThread()
		Run(core.AppRoot(func(cx *core.Scope) {
			cx.SetMainView(func(cx *core.Scope) core.Node {
				return terminal.View{Terminal: term, TestID: "terminal", Style: core.Style{
					Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
				}}
			})
		}), Options{
			Title: "Germ hidden resize test", Width: 1000, Height: 700,
			Hidden: true, MainHidden: true, test: test,
		})
	}()
	var root *window
	select {
	case root = <-test.ready:
	case <-time.After(20 * time.Second):
		t.Fatal("the hidden test window did not open")
	}
	rootSurface := &testSurface{w: root, test: test}
	t.Cleanup(func() { root.engine.Close() })

	var main *window
	for deadline := time.Now().Add(10 * time.Second); main == nil && time.Now().Before(deadline); {
		rootSurface.onMain(func() {
			for _, candidate := range test.windows {
				if candidate.hwnd != 0 {
					main = candidate
				}
			}
		})
		if main == nil {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if main == nil {
		t.Fatal("the hidden main window was not created")
	}
	if visible, _, _ := isWindowVisible.Call(main.hwnd); visible != 0 {
		t.Fatal("the resize test opened a visible window")
	}
	surface := &testSurface{w: main, test: test}
	for deadline := time.Now().Add(15 * time.Second); !strings.Contains(term.Text(), "UCRT64") && time.Now().Before(deadline); {
		time.Sleep(25 * time.Millisecond)
	}
	if !strings.Contains(term.Text(), "UCRT64") {
		t.Fatalf("bash did not draw its prompt: %q", term.Text())
	}

	// Start the reporter before the first resize and send no further input.
	// This measures ConPTY independently of Readline's post-resize input handling.
	initialCols, initialRows := term.Size()
	term.Send([]byte("while true; do stty size; sleep 0.05; done\r"))
	if cols, rows := germWaitSttySize(term, initialCols, initialRows); cols != initialCols || rows != initialRows {
		t.Fatalf("stty did not become ready at %d×%d: got %d×%d; output: %q",
			initialCols, initialRows, cols, rows, term.Text())
	}

	previousCols, previousRows := initialCols, initialRows
	for _, size := range []driver.Size{{Width: 1400, Height: 1000}, {Width: 900, Height: 600}, {Width: 1200, Height: 800}} {
		if err := surface.Resize(size); err != nil {
			t.Fatal(err)
		}
		surface.Sync()
		wantCols, wantRows := term.Size()
		if wantCols == previousCols && wantRows == previousRows {
			t.Fatalf("WM_SIZE to %+v left the terminal at %d×%d", size, wantCols, wantRows)
		}
		if cols, rows := germWaitSttySize(term, wantCols, wantRows); cols != wantCols || rows != wantRows {
			t.Fatalf("after WM_SIZE to %+v stty reports %d rows, %d columns; terminal is %d×%d; output: %q",
				size, rows, cols, wantCols, wantRows, term.Text())
		}
		previousCols, previousRows = wantCols, wantRows
	}
}
