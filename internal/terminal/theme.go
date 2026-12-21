package terminal

import (
	"github.com/mengzhuo/germ/internal/terminal/internal/vt"
)

// Theme is the colors of a terminal, which programs may change (OSC 4,
// 10, 11, 12) until the terminal resets. GhosttyTheme returns Ghostty's
// themes. A zero color is unset.
type Theme struct {
	Foreground, Background Color
	// Cursor colors the cursor: the foreground when unset. CursorText
	// colors the text under a block cursor: the background when unset.
	Cursor, CursorText Color
	// Selection highlights the selected text: the foreground, a third
	// opaque, when unset. SelectionText colors the selected text: its own
	// colors when unset.
	Selection, SelectionText Color
	// Search, SearchText, SearchSelected and SearchSelectedText are the backgrounds and foregrounds of search matches and the current match. Unset colors use gold backgrounds and black text.
	Search, SearchText, SearchSelected, SearchSelectedText Color
	// Palette holds the 16 colors of programs: black, red, green, yellow,
	// blue, magenta, cyan and white, then their bright kinds.
	Palette [16]Color
}

// DarkTheme returns Visual Studio Code's dark terminal colors.
func DarkTheme() *Theme {
	return &Theme{
		Foreground: RGB(0xcccccc), Background: RGB(0x1e1e1e),
		Palette: [16]Color{
			RGB(0x000000), RGB(0xcd3131), RGB(0x0dbc79), RGB(0xe5e510),
			RGB(0x2472c8), RGB(0xbc3fbc), RGB(0x11a8cd), RGB(0xe5e5e5),
			RGB(0x666666), RGB(0xf14c4c), RGB(0x23d18b), RGB(0xf5f543),
			RGB(0x3b8eea), RGB(0xd670d6), RGB(0x29b8db), RGB(0xffffff),
		},
	}
}

// LightTheme returns Visual Studio Code's light terminal colors.
func LightTheme() *Theme {
	return &Theme{
		Foreground: RGB(0x333333), Background: RGB(0xffffff),
		Palette: [16]Color{
			RGB(0x000000), RGB(0xcd3131), RGB(0x00bc00), RGB(0x949800),
			RGB(0x0451a5), RGB(0xbc05bc), RGB(0x0598bc), RGB(0x555555),
			RGB(0x666666), RGB(0xcd3131), RGB(0x14ce14), RGB(0xb5ba00),
			RGB(0x0451a5), RGB(0xbc05bc), RGB(0x0598bc), RGB(0xa5a5a5),
		},
	}
}

var themes = [2]*Theme{LightTheme(), DarkTheme()}

func defaultTheme(dark bool) *Theme {
	if dark {
		return themes[1]
	}
	return themes[0]
}

// dark reports whether the theme's background is dark.
func (th *Theme) dark() bool {
	b := rgb(th.Background)
	return 299*int(b.R)+587*int(b.G)+114*int(b.B) < 128*1000
}

// palette returns the 256 colors of the theme: its 16, the 6×6×6 cube and
// the 24 grays of xterm.
func (th *Theme) palette() *[256]vt.RGB {
	var p [256]vt.RGB
	for i, c := range th.Palette {
		p[i] = rgb(c)
	}
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	for i := range 216 {
		p[16+i] = vt.RGB{R: levels[i/36], G: levels[i/6%6], B: levels[i%6]}
	}
	for i := range 24 {
		v := uint8(8 + 10*i)
		p[232+i] = vt.RGB{R: v, G: v, B: v}
	}
	return &p
}

// apply makes the theme the terminal's defaults.
func (th *Theme) apply(t *vt.Terminal) {
	var cursor *vt.RGB
	if th.Cursor != 0 {
		c := rgb(th.Cursor)
		cursor = &c
	}
	t.SetColors(rgb(th.Foreground), rgb(th.Background), cursor, th.palette())
}

func rgb(c Color) vt.RGB { return vt.RGB{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8)} }

func color(c vt.RGB) Color { return RGB(uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)) }
