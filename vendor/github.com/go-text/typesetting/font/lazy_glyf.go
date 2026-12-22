// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

// Lazy glyf support: a CJK font has tens of thousands of glyphs, but a
// terminal session usually paints a small subset. Parsing every glyph's
// contour points up front costs tens of MB (SimpleGlyph.parsePoints on the
// Microsoft YaHei fallback alone). Keep the raw glyf bytes and parse only
// the reaches of whatever is rendered; metrics need only the 10-byte header.

import (
	"encoding/binary"
	"sync"

	"github.com/go-text/typesetting/font/opentype/tables"
)

const lazyGlyphCacheLimit = 2048

// lazyGlyf keeps only a bounded window of decoded glyphs. Normal terminal text
// reuses the same few hundred glyphs; a long Chinese log may touch most of a
// 20k-glyph font, and retaining all of them would restore the old eager cost.
type lazyGlyf struct {
	data []byte
	loca []uint32

	mu    sync.Mutex
	cache map[tables.GlyphID]*tables.Glyph
	order []tables.GlyphID
	next  int
}

// span returns the byte range of gid in the glyf table. An empty glyph has
// start == end and is valid (the original eager parser left it as a zero
// Glyph); an out-of-range gid is not valid.
func (l *lazyGlyf) span(gid tables.GlyphID) (start, end int, ok bool) {
	i := int(gid)
	if i < 0 || i+1 >= len(l.loca) {
		return 0, 0, false
	}
	s, e := l.loca[i], l.loca[i+1]
	if s > e || e > uint32(len(l.data)) {
		return 0, 0, false
	}
	return int(s), int(e), true
}

// glyphHeader decodes only the glyph bbox fields. Glyph extents use only
// XMin/YMin/XMax/YMax, so shaping does not need the contour points.
func (l *lazyGlyf) glyphHeader(gid tables.GlyphID) (tables.Glyph, bool) {
	if g, ok := l.cached(gid); ok {
		return *g, true
	}
	s, e, ok := l.span(gid)
	if !ok {
		return tables.Glyph{}, false
	}
	if s == e {
		return tables.Glyph{}, true
	}
	if e-s < 10 {
		return tables.Glyph{}, false
	}
	src := l.data[s:e]
	return tables.Glyph{
		XMin: int16(binary.BigEndian.Uint16(src[2:])),
		YMin: int16(binary.BigEndian.Uint16(src[4:])),
		XMax: int16(binary.BigEndian.Uint16(src[6:])),
		YMax: int16(binary.BigEndian.Uint16(src[8:])),
	}, true
}

// glyph returns the fully decoded glyph (including points) on first use.
func (l *lazyGlyf) glyph(gid tables.GlyphID) (tables.Glyph, bool) {
	if g, ok := l.cached(gid); ok {
		return *g, true
	}
	s, e, ok := l.span(gid)
	if !ok {
		return tables.Glyph{}, false
	}
	if s == e {
		return tables.Glyph{}, true
	}
	parsed, _, err := tables.ParseGlyph(l.data[s:e])
	if err != nil {
		return tables.Glyph{}, false
	}
	return *l.store(gid, parsed), true
}

func (l *lazyGlyf) cached(gid tables.GlyphID) (*tables.Glyph, bool) {
	l.mu.Lock()
	g, ok := l.cache[gid]
	l.mu.Unlock()
	return g, ok
}

func (l *lazyGlyf) store(gid tables.GlyphID, g tables.Glyph) *tables.Glyph {
	l.mu.Lock()
	defer l.mu.Unlock()
	if old, ok := l.cache[gid]; ok {
		return old
	}
	if l.cache == nil {
		l.cache = make(map[tables.GlyphID]*tables.Glyph, 64)
	}
	if len(l.order) < lazyGlyphCacheLimit {
		l.order = append(l.order, gid)
	} else {
		delete(l.cache, l.order[l.next])
		l.order[l.next] = gid
		l.next = (l.next + 1) % lazyGlyphCacheLimit
	}
	l.cache[gid] = &g
	return &g
}

func (f *Font) glyfLen() int {
	if f.glyfLazy != nil {
		return len(f.glyfLazy.loca) - 1
	}
	return len(f.glyf)
}

func (f *Font) hasGlyf() bool { return f.glyfLazy != nil || f.glyf != nil }

func (f *Font) glyphFor(gid tables.GlyphID) (tables.Glyph, bool) {
	if f.glyfLazy != nil {
		return f.glyfLazy.glyph(gid)
	}
	if int(gid) >= len(f.glyf) {
		return tables.Glyph{}, false
	}
	return f.glyf[gid], true
}

func (f *Font) glyphHeaderFor(gid tables.GlyphID) (tables.Glyph, bool) {
	if f.glyfLazy != nil {
		return f.glyfLazy.glyphHeader(gid)
	}
	if int(gid) >= len(f.glyf) {
		return tables.Glyph{}, false
	}
	return f.glyf[gid], true
}
