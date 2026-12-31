// SPDX-License-Identifier: Unlicense OR MIT

package text

import (
	"hash/maphash"
	"image"
	"sync/atomic"

	giofont "gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"golang.org/x/image/math/fixed"
)

// lruSlot is one direct-mapped cache slot. The cache is a derived-value
// cache: a collision only causes a miss and recomputation, never wrong data.
type lruSlot[K comparable, V any] struct {
	key   K
	value V
	valid bool
	// hot is the CLOCK reference bit used by byte-budgeted glyph caches.
	hot bool
}

// lru is a fixed-slot, direct-mapped hash cache. It replaces the previous
// map+linked-list LRU: Get/Put do one comparable hash and key check, never
// allocate an entry, and retain at most lruSlots values. A slot collision
// evicts the old value; callers already treat a miss as "compute again".
type lru[K comparable, V any] struct {
	slots  []lruSlot[K, V]
	seed   maphash.Seed
	seeded bool
}

const lruSlots = 1024

// slotFor returns the direct-mapped slot for k, allocating the slot table
// on first use.
func (l *lru[K, V]) slotFor(k K) *lruSlot[K, V] {
	if len(l.slots) != lruSlots {
		l.slots = make([]lruSlot[K, V], lruSlots)
	}
	return &l.slots[l.index(k)]
}

func (l *lru[K, V]) index(k K) int {
	if !l.seeded {
		l.seed = maphash.MakeSeed()
		l.seeded = true
	}
	return int(maphash.Comparable(l.seed, k) % lruSlots)
}

// Get fetches the value associated with the given key, if any.
func (l *lru[K, V]) Get(k K) (V, bool) {
	if len(l.slots) != lruSlots {
		var v V
		return v, false
	}
	slot := &l.slots[l.index(k)]
	if slot.valid && slot.key == k {
		return slot.value, true
	}
	var v V
	return v, false
}

// Put stores the value at the slot selected by the key, replacing any
// colliding entry.
func (l *lru[K, V]) Put(k K, v V) {
	slot := l.slotFor(k)
	slot.key = k
	slot.value = v
	slot.valid = true
}

type bitmapCache = lru[GlyphID, bitmap]

type bitmap struct {
	img  paint.ImageOp
	size image.Point
}

type layoutCache = lru[layoutKey, document]

type glyphValue[V any] struct {
	v      V
	glyphs []glyphInfo
}

type glyphLRU[V any] struct {
	seed  uint64
	cache lru[uint64, glyphValue[V]]

	// weight and budget bound the total encoded size of cached values. A zero
	// budget leaves the slot count as the only bound. Eviction is CLOCK by
	// bytes: hits set a slot's hot bit, and the hand sweeps slots clearing hot
	// bits before evicting the next cold value. A miss only recomputes the
	// derived value (a glyph outline or bitmap op).
	// used is the sum of weight(v) over the valid slots.
	weight func(V) int
	budget int
	used   int
	hand   int
}

var seed atomic.Uint32

// hashGlyphs computes a hash key based on the ID and X offset of
// every glyph in the slice.
func (c *glyphLRU[V]) hashGlyphs(gs []Glyph) uint64 {
	if c.seed == 0 {
		c.seed = uint64(seed.Add(3900798947))
	}
	if len(gs) == 0 {
		return 0
	}

	h := c.seed
	firstX := gs[0].X
	for _, g := range gs {
		h += uint64(g.X - firstX)
		h *= 6585573582091643
		h += uint64(g.ID)
		h *= 3650802748644053
	}

	return h
}

func (c *glyphLRU[V]) Get(key uint64, gs []Glyph) (V, bool) {
	if len(c.cache.slots) == lruSlots {
		slot := &c.cache.slots[c.cache.index(key)]
		if slot.valid && slot.key == key && gidsEqual(slot.value.glyphs, gs) {
			slot.hot = true
			return slot.value.v, true
		}
	}
	var v V
	return v, false
}

func (c *glyphLRU[V]) Put(key uint64, glyphs []Glyph, v V) {
	gids := make([]glyphInfo, len(glyphs))
	firstX := fixed.I(0)
	for i, glyph := range glyphs {
		if i == 0 {
			firstX = glyph.X
		}
		// Cache glyph X offsets relative to the first glyph.
		gids[i] = glyphInfo{ID: glyph.ID, X: glyph.X - firstX}
	}
	val := glyphValue[V]{
		glyphs: gids,
		v:      v,
	}
	if c.budget > 0 && c.weight != nil {
		n := c.weight(v)
		if n > c.budget {
			// A value larger than the whole cache must not evict the entry
			// that happens to share its slot.
			return
		}
		slot := c.cache.slotFor(key)
		if slot.valid {
			c.used -= c.weight(slot.value.v)
			// Drop the cache's reference before eviction: CallOps already
			// recorded in other Ops keep their own reference to the old ops
			// block, and the empty slot must not be evicted twice.
			*slot = lruSlot[uint64, glyphValue[V]]{}
		}
		if c.used > c.budget {
			c.used = c.budget
		}
		if c.used+n > c.budget {
			c.evictFor(n)
		}
		if c.used+n > c.budget {
			return
		}
		*slot = lruSlot[uint64, glyphValue[V]]{key: key, value: val, valid: true, hot: true}
		c.used += n
		return
	}
	c.cache.Put(key, val)
}

// evictFor makes room for n bytes using CLOCK. It stops when the budget is
// satisfied or no evictable slot remains.
func (c *glyphLRU[V]) evictFor(n int) {
	slots := c.cache.slots
	if len(slots) == 0 {
		return
	}
	for c.used+n > c.budget {
		evicted := false
		sawValid := false
		for range slots {
			if c.hand >= len(slots) {
				c.hand = 0
			}
			slot := &slots[c.hand]
			c.hand++
			if !slot.valid {
				continue
			}
			sawValid = true
			if slot.hot {
				slot.hot = false
				continue
			}
			c.used -= c.weight(slot.value.v)
			*slot = lruSlot[uint64, glyphValue[V]]{}
			evicted = true
			break
		}
		if evicted {
			continue
		}
		if !sawValid {
			break
		}
		// Every valid slot was hot; their bits are now clear, so a second
		// sweep can evict one.
	}
	if c.used < 0 {
		c.used = 0
	}
}

type pathCache = glyphLRU[clip.PathSpec]

type bitmapShapeCache = glyphLRU[op.CallOp]

type glyphInfo struct {
	ID GlyphID
	X  fixed.Int26_6
}

type layoutKey struct {
	ppem               fixed.Int26_6
	maxWidth, minWidth int
	maxLines           int
	str                string
	truncator          string
	locale             system.Locale
	font               giofont.Font
	forceTruncate      bool
	wrapPolicy         WrapPolicy
	lineHeight         fixed.Int26_6
	lineHeightScale    float32
}

func gidsEqual(a []glyphInfo, glyphs []Glyph) bool {
	if len(a) != len(glyphs) {
		return false
	}
	firstX := fixed.Int26_6(0)
	for i := range a {
		if i == 0 {
			firstX = glyphs[i].X
		}
		// Cache glyph X offsets relative to the first glyph.
		if a[i].ID != glyphs[i].ID || a[i].X != (glyphs[i].X-firstX) {
			return false
		}
	}
	return true
}
