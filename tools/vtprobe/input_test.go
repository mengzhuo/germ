package vtprobe

import (
	"fmt"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	vt "github.com/charmbracelet/x/vt"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTraditionalKeys(t *testing.T) {
	forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
		switch name {
		case "ghostty":
			app, ref := startGhostView(t, engine)
			app.Post(ref.Focus)
			app.Settle()
			app.Key("up")
			app.Key("enter")
		case "x/vt":
			x := engine.(*xvtEngine).emu
			x.SendKey(uv.KeyPressEvent{Code: vt.KeyUp})
			x.SendKey(uv.KeyPressEvent{Code: vt.KeyEnter})
		}
		got := string(drainT(t, engine, transport.capture))
		if got != "\x1b[A\r" {
			t.Errorf("DIFF engine=%s keys=%q", name, got)
		}
	})
}

func TestTraditionalMouse(t *testing.T) {
	for _, sgr := range []bool{false, true} {
		t.Run(fmt.Sprintf("sgr-%t", sgr), func(t *testing.T) {
			var ghostPress, ghostRelease string
			forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
				mode := "\x1b[?1000h"
				if sgr {
					mode += "\x1b[?1006h"
				}
				if err := engine.Feed([]byte(mode)); err != nil {
					t.Fatal(err)
				}
				_ = drainT(t, engine, transport.capture)
				switch name {
				case "ghostty":
					app, _ := startGhostView(t, engine)
					app.MouseDown("id:terminal-screen", core.MouseButtonLeft)
					ghostPress = string(drainT(t, engine, transport.capture))
					app.MouseUp("id:terminal-screen", core.MouseButtonLeft)
					ghostRelease = string(drainT(t, engine, transport.capture))
				case "x/vt":
					var button, mouseX, mouseY int
					var final byte
					if sgr {
						if _, err := fmt.Sscanf(ghostPress, "\x1b[<%d;%d;%d%c", &button, &mouseX, &mouseY, &final); err != nil {
							t.Errorf("DIFF parse Ghostty press %q: %v", ghostPress, err)
							return
						}
					} else {
						if len(ghostPress) != 6 || ghostPress[:3] != "\x1b[M" {
							t.Errorf("DIFF Ghostty X10 press %x", ghostPress)
							return
						}
						mouseX, mouseY = int(ghostPress[4])-32, int(ghostPress[5])-32
					}
					mouse := uv.Mouse{X: mouseX - 1, Y: mouseY - 1, Button: uv.MouseLeft}
					x := engine.(*xvtEngine).emu
					x.SendMouse(uv.MouseClickEvent(mouse))
					press := string(drainT(t, engine, transport.capture))
					x.SendMouse(uv.MouseReleaseEvent(mouse))
					release := string(drainT(t, engine, transport.capture))
					if press != ghostPress || release != ghostRelease {
						t.Errorf("DIFF mouse ghost=%q/%q x/vt=%q/%q", ghostPress, ghostRelease, press, release)
					}
				}
			})
		})
	}
}

func startGhostView(t *testing.T, engine Engine) (*nsgotest.App, *terminal.Ref) {
	t.Helper()
	ref := &terminal.Ref{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return terminal.View{
			Terminal: engine.(*ghostEngine).term,
			Ref:      ref,
			TestID:   "terminal",
			Style:    core.Style{Width: core.Pct(100), Height: core.Pct(100)},
		}
	}, nsgotest.Size(640, 320), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:terminal-screen") })
	app.Settle()
	return app, ref
}
