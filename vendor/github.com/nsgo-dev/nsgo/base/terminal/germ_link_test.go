package terminal

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Control-clicking a text URL or an OSC 8 link opens it through the host.
func TestGermControlClickOpensLinks(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	term.Feed([]byte("\x1b[2J\x1b[Hhttps://plain.example/doc\r\n" +
		"\x1b]8;;https://osc8.example\x1b\\osc8link\x1b]8;;\x1b\\"))
	app.Settle()
	term.mu.Lock()
	plain := term.linkAt(2, 0)
	osc := term.linkAt(2, 1)
	term.mu.Unlock()
	if plain.url != "https://plain.example/doc" || osc.url != "https://osc8.example" {
		t.Fatalf("links = text %+v, OSC 8 %+v", plain, osc)
	}
	mods := core.Modifiers{Control: true}
	app.PressAtWith("id:terminal-screen", behaviorMouseAt(app, ref, 2, 0), mods)
	app.PressAtWith("id:terminal-screen", behaviorMouseAt(app, ref, 2, 1), mods)
	app.WaitUntil(3*time.Second, func() bool { return len(app.OpenedURLs) == 2 })
	if len(app.OpenedURLs) != 2 || app.OpenedURLs[0] != "https://plain.example/doc" || app.OpenedURLs[1] != "https://osc8.example" {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}

// A URL on a screen that has scrollback still resolves and opens.
func TestGermControlClickOpensLinkWithScrollback(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	var b []byte
	for i := 0; i < 80; i++ {
		b = append(b, []byte("history line\r\n")...)
	}
	b = append(b, []byte("\x1b[2J\x1b[Hhttps://scroll.example/doc")...)
	term.Feed(b)
	app.Settle()
	term.mu.Lock()
	link := term.linkAt(2, 0)
	term.mu.Unlock()
	if link.url != "https://scroll.example/doc" {
		t.Fatalf("link with scrollback = %+v", link)
	}
	app.PressAtWith("id:terminal-screen", behaviorMouseAt(app, ref, 2, 0), core.Modifiers{Control: true})
	app.WaitUntil(3*time.Second, func() bool { return len(app.OpenedURLs) == 1 })
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://scroll.example/doc" {
		t.Fatalf("opened URLs with scrollback = %v", app.OpenedURLs)
	}
}

// A wrapped URL is found in scrolled-back history too, as upstream's
// TestLinkPastViewport checks.
func TestGermLinkPastViewport(t *testing.T) {
	_, term, _, _ := behaviorMouseApp(t)
	term.Resize(20, 4)
	url := "https://example.com/" + strings.Repeat("x", 25)
	term.Feed([]byte("\x1b[2J\x1b[H" + url + strings.Repeat("\r\nmore", 8)))
	term.mu.Lock()
	defer term.mu.Unlock()
	y, ok := 0, false
	for r := range term.term.ScrollbackRows() + 4 {
		if text, _ := term.term.ScreenRowText(r); strings.HasPrefix(string(text), "https:") {
			y, ok = r, true
			break
		}
	}
	if !ok {
		t.Fatal("the URL is not in the scrollback")
	}
	term.term.ScrollToRow(y + 1)
	got := linkAt(term.term, 3, 0)
	if got.url != url || len(got.spans) != 2 || got.spans[0] != (linkSpan{0, 0, 19}) || got.spans[1] != (linkSpan{1, 0, 4}) {
		t.Errorf("link %+v", got)
	}
}

// A program capturing the mouse does not take a Control-click on a link.
func TestGermControlClickOpensLinkWithMouseTracking(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h\x1b[2J\x1b[H" +
		"\x1b]8;;https://tracked.example\x1b\\tracked\x1b]8;;\x1b\\"))
	app.Settle()
	app.PressAtWith("id:terminal-screen", behaviorMouseAt(app, ref, 2, 0), core.Modifiers{Control: true})
	app.WaitUntil(3*time.Second, func() bool { return len(app.OpenedURLs) == 1 })
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://tracked.example" {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}

// URLs shown by a full-screen program on the alternate screen open too.
func TestGermControlClickOpensLinkOnAlternateScreen(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	term.Feed([]byte("\x1b[?1049h\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h\x1b[2J\x1b[H" +
		"https://alt.example/doc\r\n" +
		"\x1b]8;;https://alt-osc8.example\x1b\\altlink\x1b]8;;\x1b\\"))
	app.Settle()
	term.mu.Lock()
	plain := term.linkAt(2, 0)
	osc := term.linkAt(2, 1)
	term.mu.Unlock()
	if plain.url != "https://alt.example/doc" || osc.url != "https://alt-osc8.example" {
		t.Fatalf("alternate-screen links = text %+v, OSC 8 %+v", plain, osc)
	}
	mods := core.Modifiers{Control: true}
	app.PressAtWith("id:terminal-screen", behaviorMouseAt(app, ref, 2, 0), mods)
	app.PressAtWith("id:terminal-screen", behaviorMouseAt(app, ref, 2, 1), mods)
	app.WaitUntil(3*time.Second, func() bool { return len(app.OpenedURLs) == 2 })
	if len(app.OpenedURLs) != 2 || app.OpenedURLs[0] != "https://alt.example/doc" || app.OpenedURLs[1] != "https://alt-osc8.example" {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}

// Windows sends the mouse-button event before the press events; a link click
// must open in that order too, even while the program captures the mouse.
func TestGermMouseDownThenPressOpensLink(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h\x1b[2J\x1b[H" +
		"\x1b]8;;https://order.example\x1b\\ordered\x1b]8;;\x1b\\"))
	app.Settle()
	point := behaviorMouseAt(app, ref, 2, 0)
	app.Post(func() {
		mods := core.Modifiers{Control: true}
		mouse := core.MouseButtonEvent{Position: point, Button: core.MouseButtonLeft, Modifiers: mods, Clicks: 1}
		press := core.PressEvent{Position: point, Modifiers: mods, Clicks: 1}
		ref.v.mouseDown(mouse)
		ref.v.pressDown(press)
		ref.v.mouseUp(mouse)
		ref.v.pressUp(press)
	})
	app.Settle()
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://order.example" {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}

// A TUI can repaint between the press and the release; the link pressed is
// still the link the click activates.
func TestGermLinkPressSurvivesScreenRedraw(t *testing.T) {
	app, term, _, ref := behaviorMouseApp(t)
	term.Feed([]byte("\x1b[?1049h\x1b[?1000h\x1b[?1003h\x1b[?1006h\x1b[2J\x1b[H" +
		"\x1b]8;;https://redraw.example\x1b\\redrawn\x1b]8;;\x1b\\"))
	app.Settle()
	point := behaviorMouseAt(app, ref, 2, 0)
	mods := core.Modifiers{Control: true}
	app.Post(func() {
		ref.v.mouseDown(core.MouseButtonEvent{Position: point, Button: core.MouseButtonLeft, Modifiers: mods, Clicks: 1})
		ref.v.pressDown(core.PressEvent{Position: point, Modifiers: mods, Clicks: 1})
	})
	app.Settle()
	// The program keeps drawing while the button is down.
	term.Feed([]byte("\x1b[2J\x1b[Hworking..."))
	app.Settle()
	app.Post(func() {
		ref.v.mouseUp(core.MouseButtonEvent{Position: point, Button: core.MouseButtonLeft, Modifiers: mods, Clicks: 1})
		ref.v.pressUp(core.PressEvent{Position: point, Modifiers: mods, Clicks: 1})
	})
	app.Settle()
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://redraw.example" {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}
