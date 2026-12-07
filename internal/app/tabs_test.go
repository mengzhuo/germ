package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/mengzhuo/germ/internal/config"
)

func TestCloseAtKeepsTheActiveSession(t *testing.T) {
	c := newCounting(t)
	for range 3 {
		c.Open()
	}
	if _, active := c.snapshot(); active != 2 {
		t.Fatalf("active = %d, want the third tab", active)
	}
	if err := c.CloseSession(0); err != nil {
		t.Fatal(err)
	}
	if tabs, active := c.snapshot(); len(tabs) != 2 || active != 1 {
		t.Fatalf("closing an earlier inactive tab: %d tabs, active %d", len(tabs), active)
	}
	if !c.created[0].closed || c.created[1].closed || c.created[2].closed {
		t.Fatal("closing by index closed the wrong process")
	}
	if err := c.CloseSession(1); err != nil {
		t.Fatal(err)
	}
	if tabs, active := c.snapshot(); len(tabs) != 1 || active != 0 || !c.created[2].closed || c.created[1].closed {
		t.Fatalf("closing the active tab selected the wrong neighbour: %d tabs, active %d", len(tabs), active)
	}
	if err := c.closeAt(-1); err == nil {
		t.Fatal("a negative session index was accepted")
	}
	if err := c.closeAt(1); err == nil {
		t.Fatal("an out-of-range session index was accepted")
	}
	c.CloseActive()
	if tabs, active := c.snapshot(); len(tabs) != 0 || active != -1 || !c.created[1].closed {
		t.Fatalf("closing the last tab: %d tabs, active %d", len(tabs), active)
	}
}

func tabTestApp(t *testing.T) (*counting, *nsgotest.App) {
	t.Helper()
	c := newCounting(t)
	t.Cleanup(c.Close)
	app := nsgotest.Start(t, c.Root,
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(1200, 800))
	return c, app
}

func TestTitleBarTabsHaveIndependentCloseButtons(t *testing.T) {
	c, app := tabTestApp(t)
	var request *nsgotest.WindowRequest
	for i := range app.Window {
		if app.Window[i].Action == nsgotest.WindowSetTitleBar {
			request = &app.Window[i]
		}
	}
	if request == nil || request.TitleBar != desktop.TitleBarHidden || request.Height != 40 {
		t.Fatalf("title bar request = %+v", request)
	}
	strip := app.Find("id:tab-strip")
	if strip.Props.WindowDrag != core.WindowDragOn {
		t.Fatalf("title bar drag = %v, want on", strip.Props.WindowDrag)
	}
	var padding core.Edges
	app.Post(func() {
		bar, safe := desktop.TitleBar(c.cx), core.Insets(c.cx)
		padding = core.Edges{Top: safe.Top, Left: 8 + bar.Left + safe.Left, Right: 8 + bar.Right + safe.Right}
	})
	app.Settle()
	stripFrame := strip.WindowFrame()
	first := app.Find("id:tab-0").WindowFrame()
	last := app.Find("id:open-settings").WindowFrame()
	if first.Origin.X-stripFrame.Origin.X != padding.Left {
		t.Fatalf("title bar leading inset = %v, want %v", first.Origin.X-stripFrame.Origin.X, padding.Left)
	}
	if got := stripFrame.Origin.X + stripFrame.Size.Width - last.Origin.X - last.Size.Width; got != padding.Right {
		t.Fatalf("title bar trailing inset = %v, want %v", got, padding.Right)
	}

	c.Open()
	app.Settle()
	tab, close := app.Find("id:tab-1"), app.Find("id:tab-close-1")
	if tab.Parent == nil || tab.Parent != close.Parent {
		t.Fatal("the tab and its close button are not siblings")
	}
	app.Press("id:tab-close-0")
	app.Settle()
	if tabs, active := c.snapshot(); len(tabs) != 1 || active != 0 {
		t.Fatalf("close button: %d tabs, active %d", len(tabs), active)
	}
	if app.Exists("id:tab-close-1") || !app.Exists("id:tab-close-0") {
		t.Fatal("close buttons were not reindexed")
	}
	app.Press("id:tab-close-0")
	app.Settle()
	if !app.Exists("id:new-session") {
		t.Fatal("closing the last tab did not show the empty state")
	}
}

func TestTabLabelIsVerticallyCentered(t *testing.T) {
	_, app := tabTestApp(t)
	button := app.Find("id:tab-0").WindowFrame()
	label := app.Find("id:tab-label-0").WindowFrame()
	buttonCenter := button.Origin.Y + button.Size.Height/2
	labelCenter := label.Origin.Y + label.Size.Height/2
	if delta := labelCenter - buttonCenter; delta < -0.5 || delta > 0.5 {
		t.Fatalf("label center %.3f is %.3f points from button center %.3f (button %+v, label %+v)", labelCenter, delta, buttonCenter, button, label)
	}
}

func TestWindowBorderFollowsUIAppearance(t *testing.T) {
	c, app := tabTestApp(t)
	for _, appearance := range []string{"light", "dark", "auto"} {
		c.updateConfig(func(cfg *config.Config) { cfg.Appearance = appearance })
		app.Settle()
		var palette core.Palette
		app.Post(func() { palette = c.cx.Palette() })
		app.Settle()
		var latest *nsgotest.WindowRequest
		for i := range app.Window {
			if app.Window[i].Action == nsgotest.WindowSetBorderColor {
				latest = &app.Window[i]
			}
		}
		if latest == nil {
			t.Fatalf("%s appearance sent no window border color", appearance)
		}
		if latest.BorderColor != palette.Background {
			t.Errorf("%s window border = %08x, want background %08x", appearance, uint32(latest.BorderColor), uint32(palette.Background))
		}
	}
}

func TestTabColorsFollowTheUIAppearance(t *testing.T) {
	c, app := tabTestApp(t)
	c.Open()
	c.Activate(0)
	app.Settle()
	for _, appearance := range []string{"light", "dark", "auto"} {
		c.updateConfig(func(cfg *config.Config) { cfg.Appearance = appearance })
		app.Settle()
		var palette core.Palette
		app.Post(func() { palette = c.cx.Palette() })
		app.Settle()
		if got := app.Find("id:tab-face-0").Style.Background; got != palette.Background {
			t.Errorf("%s active tab background = %v, want UI color %v", appearance, got, palette.Background)
		}
		if got := app.Find("id:tab-label-0").TextStyle.Color; got != palette.Text {
			t.Errorf("%s active tab text = %v, want UI color %v", appearance, got, palette.Text)
		}
	}

	c.updateConfig(func(cfg *config.Config) {
		cfg.Appearance = "dark"
		cfg.Theme.Palette = append([]string(nil), standardANSIPalette[:]...)
	})
	app.Settle()
	var palette core.Palette
	app.Post(func() { palette = c.cx.Palette() })
	app.Settle()
	if got := app.Find("id:tab-face-0").Style.Background; got != palette.Background {
		t.Fatalf("ANSI palette changed the tab color: %v, want %v", got, palette.Background)
	}
	app.Hover("id:tab-face-1")
	app.Settle()
	if got := app.Find("id:tab-face-1").Style.Background; got != palette.SurfaceHover {
		t.Errorf("inactive tab hover = %v, want %v", got, palette.SurfaceHover)
	}
}
