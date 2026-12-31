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

	// shared, when set, makes decoded glyphs shared across shaper rebuilds
	// (a new Font instance for the same file) instead of local to this Font.
	shared *sharedGlyphFont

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
	if l.shared != nil {
		return sharedGlyphCache.get(l.shared, gid)
	}
	l.mu.Lock()
	g, ok := l.cache[gid]
	l.mu.Unlock()
	return g, ok
}

func (l *lazyGlyf) store(gid tables.GlyphID, g tables.Glyph) *tables.Glyph {
	if l.shared != nil {
		return sharedGlyphCache.put(l.shared, gid, g)
	}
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

// sharedGlyphCacheLimit bounds decoded glyphs retained across shaper rebuilds.
// A terminal session normally touches only a few hundred glyphs; CJK logs can
// touch thousands, so this is a ring with oldest-entry eviction.
const sharedGlyphCacheLimit = 16384 // 4× the initial 4096-slot ring

// sharedGlyphFont turns a glyph ID directly into a ring slot index, avoiding
// hashing (font, gid) on every glyph lookup. The zero index means miss.
type sharedGlyphFont struct {
	key   string
	index []int32 // gid -> ring slot + 1
}

type sharedGlyphSlot struct {
	font  *sharedGlyphFont
	gid   tables.GlyphID
	glyph *tables.Glyph
}

type sharedGlyphStore struct {
	mu    sync.Mutex
	fonts []*sharedGlyphFont
	slots []sharedGlyphSlot
	next  int
}

var sharedGlyphCache sharedGlyphStore

// font finds or creates the shared cache namespace for a font. This runs once
// per parsed font (not per glyph); only this registration uses a linear scan
// over the handful of installed fonts in a collection.
func (s *sharedGlyphStore) font(key string, nGlyphs int) *sharedGlyphFont {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.fonts {
		if f.key == key {
			if n := len(f.index); n < nGlyphs {
				next := make([]int32, nGlyphs)
				copy(next, f.index)
				f.index = next
			}
			return f
		}
	}
	f := &sharedGlyphFont{key: key, index: make([]int32, nGlyphs)}
	s.fonts = append(s.fonts, f)
	return f
}

func (s *sharedGlyphStore) get(font *sharedGlyphFont, gid tables.GlyphID) (*tables.Glyph, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if int(gid) >= len(font.index) {
		return nil, false
	}
	slot := font.index[gid]
	if slot == 0 {
		return nil, false
	}
	return s.slots[slot-1].glyph, true
}

func (s *sharedGlyphStore) put(font *sharedGlyphFont, gid tables.GlyphID, g tables.Glyph) *tables.Glyph {
	s.mu.Lock()
	defer s.mu.Unlock()
	if int(gid) >= len(font.index) {
		next := make([]int32, int(gid)+1)
		copy(next, font.index)
		font.index = next
	}
	if slot := font.index[gid]; slot != 0 {
		return s.slots[slot-1].glyph
	}
	var slot int
	if len(s.slots) < sharedGlyphCacheLimit {
		slot = len(s.slots)
		s.slots = append(s.slots, sharedGlyphSlot{})
	} else {
		slot = s.next
		s.next = (s.next + 1) % sharedGlyphCacheLimit
		if old := s.slots[slot]; old.font != nil {
			old.font.index[old.gid] = 0
		}
	}
	gcopy := new(tables.Glyph)
	*gcopy = g
	s.slots[slot] = sharedGlyphSlot{font: font, gid: gid, glyph: gcopy}
	font.index[gid] = int32(slot + 1)
	return gcopy
}

// ClearGlyphCache discards every shared decoded glyph. Call it when font
// configuration changes; the next shaper repopulates only glyphs it paints.
func ClearGlyphCache() {
	sharedGlyphCache.mu.Lock()
	for _, f := range sharedGlyphCache.fonts {
		for i := range f.index {
			f.index[i] = 0
		}
	}
	sharedGlyphCache.fonts = nil
	sharedGlyphCache.slots = nil
	sharedGlyphCache.next = 0
	sharedGlyphCache.mu.Unlock()
}

// SetGlyphCacheKey selects a process-wide decoded-glyph cache shared by every
// face parsed from the same font file. Must be called before glyph use.
func (f *Font) SetGlyphCacheKey(key string) {
	if f == nil || f.glyfLazy == nil {
		return
	}
	f.glyfLazy.shared = sharedGlyphCache.font(key, f.nGlyphs)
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
