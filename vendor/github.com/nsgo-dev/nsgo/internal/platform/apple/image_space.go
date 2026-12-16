//go:build darwin

package apple

import (
	"sync"

	"github.com/ebitengine/purego"
)

// Core Animation shows a layer's image in its screen's color space and
// converts one in another space on the main thread as the layer's change
// commits: on a Mac, 13 to 30 ms for 120 grid thumbnails in sRGB and as
// long for a single 4000-pixel photo, against under a millisecond for
// either already in the screen's space. A view whose backend names its
// screen's space (ImageView.SetScreenSpace) has its decodes converted to it on their
// own goroutine instead.

var (
	spaceOnce                  sync.Once
	cgImageGetBitsPerComponent func(uintptr) int
)

// inSpace returns img redrawn in space, releasing img, when img is an
// 8-bit RGB or gray image in another space; otherwise img. Deeper images,
// such as HDR ones, keep theirs.
func inSpace(img, space uintptr) uintptr {
	if img == 0 || space == 0 {
		return img
	}
	ensureAtlas()  // cgColorSpaceModel, cfEqual
	ensureCanvas() // cgContextSetBlendMode
	bitmapsLoaded.Do(loadBitmaps)
	spaceOnce.Do(func() { purego.RegisterLibFunc(&cgImageGetBitsPerComponent, cgLib, "CGImageGetBitsPerComponent") })
	cs := cgImageGetColorSpace(img)
	if cs == 0 || cs == space || cfEqual(cs, space) || cgImageGetBitsPerComponent(img) != 8 {
		return img
	}
	if cgColorSpaceModel(space) != 1 { // target bitmap context is RGB
		return img
	}
	if model := cgColorSpaceModel(cs); model != 0 && model != 1 { // monochrome, RGB
		return img
	}
	const (
		premultipliedFirst, noneSkipFirst = 2, 6
		byteOrder32Little                 = 2 << 12
		blendCopy                         = 17
	)
	info := uint32(noneSkipFirst | byteOrder32Little)
	switch cgImageGetAlphaInfo(img) & 0x1f {
	case 1, 2, 3, 4: // premultiplied or straight alpha, last or first
		info = premultipliedFirst | byteOrder32Little
	case 7: // a mask
		return img
	}
	w, h := cgImageGetWidth(img), cgImageGetHeight(img)
	if w <= 0 || h <= 0 {
		return img
	}
	ctx := cgBitmapContextCreate(0, uintptr(w), uintptr(h), 8, 0, space, info)
	if ctx == 0 {
		return img
	}
	defer Release(ctx)
	cgContextSetBlendMode(ctx, blendCopy)
	cgContextDrawImage(ctx, Rect(0, 0, float64(w), float64(h)), img)
	out := cgBitmapContextCreateImage(ctx)
	if out == 0 {
		return img
	}
	Release(img)
	return out
}
