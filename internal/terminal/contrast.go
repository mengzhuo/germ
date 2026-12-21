package terminal

import (
	"math"

	"github.com/mengzhuo/germ/internal/terminal/internal/colorspace"
)

// Emoji are color glyphs. Their text paint is not their visible colors.
func emojiRune(r rune) bool {
	return r >= 0x1f000 && r <= 0x1faff || r >= 0x2600 && r <= 0x27bf
}

func luminance(c Color) float64 {
	r, g, b, _ := c.Components()
	return colorspace.RGB{r, g, b}.Luminance()
}

func contrastRatio(a, b Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// compositeColor resolves the opacity of text or a selection against the
// cell, so faint text is checked as it appears rather than before blending.
func compositeColor(fg, bg Color) Color {
	a := float64(uint8(fg)) / 255
	channel := func(shift uint) uint32 {
		return uint32(math.Round(float64(uint8(fg>>shift))*a + float64(uint8(bg>>shift))*(1-a)))
	}
	return RGB(channel(24)<<16 | channel(16)<<8 | channel(8))
}

// minimumContrast moves only as far towards white or black as needed. Its
// endpoint is whichever can contrast most with this cell; impossible ratios
// reach that endpoint. The zero value preserves the program's colors.
func minimumContrast(fg, bg Color, ratio float64) Color {
	if !(ratio > 1) {
		return fg
	}
	ratio = min(ratio, 21)
	visible := compositeColor(fg, bg)
	if contrastRatio(visible, bg) >= ratio {
		return fg
	}
	end := RGB(0)
	if contrastRatio(RGB(0xffffff), bg) > contrastRatio(end, bg) {
		end = RGB(0xffffff)
	}
	mix := func(t float64) Color {
		ch := func(shift uint) uint32 {
			a, b := float64(uint8(visible>>shift)), float64(uint8(end>>shift))
			return uint32(math.Round(a + (b-a)*t))
		}
		return RGB(ch(24)<<16 | ch(16)<<8 | ch(8))
	}
	lo, hi := 0.0, 1.0
	for range 12 {
		mid := (lo + hi) / 2
		if contrastRatio(mix(mid), bg) >= ratio {
			hi = mid
		} else {
			lo = mid
		}
	}
	return mix(hi)
}

// MinimumContrast adjusts fg toward white or black until it reaches ratio
// against bg, leaving a colour that already passes unchanged. It is the same
// WCAG rule the old terminal view applied to text: opaque input colours,
// ratio capped at 21, 0 or 1 means keep the program's colour.
func MinimumContrast(fg, bg ScreenColor, ratio float64) ScreenColor {
	toColor := func(c ScreenColor) Color {
		return RGB(uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B))
	}
	got := minimumContrast(toColor(fg), toColor(bg), ratio)
	return ScreenColor{R: uint8(got >> 24), G: uint8(got >> 16), B: uint8(got >> 8)}
}
