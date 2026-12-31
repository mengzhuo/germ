package app

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
)

// gioIconKind selects one of the small vector icons in the window chrome.
type gioIconKind uint8

const (
	gioIconKindPlus gioIconKind = iota
	gioIconKindSliders
	gioIconKindChevron
	gioIconKindMinimize
	gioIconKindMaximize
	gioIconKindRestore
	gioIconKindClose
)

// gioIconKey identifies one painted icon state. A hover or theme-color change
// is a different entry; the geometry inside remains reusable.
type gioIconKey struct {
	kind  gioIconKind
	rect  image.Rectangle
	color color.NRGBA
	width float32
	up    bool
}

type gioCachedIcon struct {
	ops  op.Ops
	call op.CallOp
}

// The tab strip keeps at most a few icon states. Clearing on overflow bounds
// the cache when a window is resized repeatedly; recorded CallOps already in
// this frame keep their own reference to the old op block.
const gioIconCacheLimit = 128

// drawGioIcon records an icon once into a stable op block and replays it.
// Input and clickable ops stay with the caller and are still registered every
// frame; only the paint operations are cached.
func (st *gioState) drawGioIcon(gtx layout.Context, kind gioIconKind, r image.Rectangle, c color.NRGBA, w float32, up bool) {
	key := gioIconKey{kind: kind, rect: r, color: c, width: w, up: up}
	if entry, ok := st.iconCache[key]; ok {
		entry.call.Add(gtx.Ops)
		return
	}
	if st.iconCache == nil {
		st.iconCache = make(map[gioIconKey]*gioCachedIcon, 16)
	}
	if len(st.iconCache) >= gioIconCacheLimit {
		clear(st.iconCache)
	}
	entry := new(gioCachedIcon)
	rec := op.Record(&entry.ops)
	switch kind {
	case gioIconKindPlus:
		gioIconPlus(&entry.ops, r, c, w)
	case gioIconKindSliders:
		gioIconSliders(&entry.ops, r, c, w)
	case gioIconKindChevron:
		gioIconChevron(&entry.ops, r, c, w, up)
	case gioIconKindMinimize:
		gioIconMinimize(&entry.ops, r, c)
	case gioIconKindMaximize:
		gioIconMaximize(&entry.ops, r, c)
	case gioIconKindRestore:
		gioIconRestore(&entry.ops, r, c)
	case gioIconKindClose:
		gioIconClose(&entry.ops, r, c)
	}
	entry.call = rec.Stop()
	st.iconCache[key] = entry
	entry.call.Add(gtx.Ops)
}
