//go:build windows && nsgotest

package windows

import (
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestGermMaximizeGrowsTheTerminal maximizes a hidden window through the real
// button path and checks the grid follows, which is what the report says it
// does not.
func TestGermMaximizeGrowsTheTerminal(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("the emulator does not load here: %v", err)
	}
	cmd, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip("no cmd.exe")
	}
	term, err := terminal.New(terminal.Options{Command: []string{cmd, "/k"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })

	test := &testOpen{ready: make(chan *window, 1), windows: map[uint32]*window{}}
	test.options.Size = driver.Size{Width: 800, Height: 600}
	go func() {
		runtime.LockOSThread()
		Run(core.AppRoot(func(cx *core.Scope) {
			cx.SetMainView(func(cx *core.Scope) core.Node {
				// Germ's shape: a hidden title bar, a tab strip row and a body
				// that takes what is left.
				desktop.SetTitleBar(cx, desktop.TitleBarHidden, 40)
				return core.View{
					Style: core.Style{Direction: core.Column, Width: core.Pct(100), Height: core.Pct(100)},
					Children: []core.Node{
						core.View{Style: core.Style{Height: core.Pt(max(40, desktop.TitleBar(cx).Top)), FlexShrink: core.NoShrink}},
						core.View{Style: core.Style{Direction: core.Column, Width: core.Pct(100), FlexGrow: 1, FlexShrink: core.Shrink(1)},
							Children: []core.Node{terminal.View{Terminal: term, TestID: "terminal", Style: core.Style{
								Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
							}}}},
					},
				}
			})
		}), Options{
			Title: "Germ hidden maximize test", Width: 800, Height: 600,
			Hidden: true, MainHidden: true, test: test,
		})
	}()
	var root *window
	select {
	case root = <-test.ready:
	case <-time.After(20 * time.Second):
		t.Fatal("the hidden test window did not open")
	}
	if root.engine != nil {
		t.Cleanup(func() { root.engine.Close() })
	}
	var main *window
	for deadline := time.Now().Add(10 * time.Second); main == nil && time.Now().Before(deadline); {
		for _, candidate := range test.windows {
			if candidate.hwnd != 0 {
				main = candidate
			}
		}
		if main == nil {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if main == nil {
		t.Fatal("the hidden main window was not created")
	}
	surface := &testSurface{w: main, test: test}
	if visible, _, _ := isWindowVisible.Call(main.hwnd); visible != 0 {
		t.Fatal("the maximize test opened a visible window")
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		if cols, rows := term.Size(); cols > 1 && rows > 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the terminal never took a size")
		}
		time.Sleep(20 * time.Millisecond)
	}
	beforeCols, beforeRows := term.Size()

	surface.onMain(func() { showWindow.Call(main.hwnd, swMaximize) })
	surface.Sync()
	if zoomed, _, _ := isZoomed.Call(main.hwnd); zoomed == 0 {
		t.Skip("a hidden window does not maximize")
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if cols, rows := term.Size(); cols != beforeCols || rows != beforeRows {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	cols, rows := term.Size()
	t.Fatalf("maximizing left the grid at %dx%d, was %dx%d", cols, rows, beforeCols, beforeRows)
}
