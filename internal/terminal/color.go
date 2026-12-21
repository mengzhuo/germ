package terminal

// Color is the 0xRRGGBBAA value the terminal theme format has always used.
// It is the terminal engine's own colour type, with no UI-framework dependency.

type Color uint32

// RGB returns an opaque colour from 0xRRGGBB.
func RGB(hex uint32) Color { return Color(hex<<8 | 0xff) }

// Components returns red, green, blue and alpha as 0..1 values.
func (c Color) Components() (r, g, b, a float64) {
	return float64(c>>24&0xff) / 255, float64(c>>16&0xff) / 255,
		float64(c>>8&0xff) / 255, float64(c&0xff) / 255
}

// gridCell is a screen cell in row-major text-buffer coordinates.
type gridCell struct{ x, y int }
