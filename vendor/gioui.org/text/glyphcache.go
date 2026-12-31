// SPDX-License-Identifier: Unlicense OR MIT

package text

import (
	"unsafe"

	"github.com/go-text/typesetting/font"
)

// glyphDataCache retains decoded glyph contents across lines and frames. Gio
// used to call Face.GlyphData for every glyph of every re-shaped line, which
// rebuilt the glyph outline segments each time even though the same glyph IDs
// repeat throughout a terminal screen.
//
// The cache is direct-mapped and byte-budgeted. Hits set a reference bit and a
// CLOCK hand evicts cold entries when the budget is exceeded. It is owned by a
// shaperImpl, which is single-goroutine, and keyed by GlyphID (face, ppem and
// glyph id). Gio currently does not vary face coordinates; if it starts to,
// this cache must include the variation coordinates in its key or be cleared.
type glyphDataCache struct {
	entries []glyphDataEntry
	hand    int
	used    int
	budget  int
}

const glyphDataCacheSlots = 2048

type glyphDataEntry struct {
	id    GlyphID
	data  font.GlyphData
	size  int
	valid bool
	hot   bool
}

func (c *glyphDataCache) init(budget int) {
	c.budget = budget
}

func glyphDataIndex(id GlyphID) int {
	h := uint64(id) * 0x9e3779b97f4a7c15
	h ^= h >> 32
	return int(h) & (glyphDataCacheSlots - 1)
}

// peek returns the cached value without touching its CLOCK reference bit.
func (c *glyphDataCache) peek(id GlyphID) font.GlyphData {
	if len(c.entries) != glyphDataCacheSlots {
		return nil
	}
	slot := &c.entries[glyphDataIndex(id)]
	if slot.valid && slot.id == id {
		return slot.data
	}
	return nil
}

func (c *glyphDataCache) get(id GlyphID) (font.GlyphData, bool) {
	if len(c.entries) != glyphDataCacheSlots {
		return nil, false
	}
	slot := &c.entries[glyphDataIndex(id)]
	if slot.valid && slot.id == id {
		slot.hot = true
		return slot.data, true
	}
	return nil, false
}

func (c *glyphDataCache) put(id GlyphID, data font.GlyphData) {
	if c.budget <= 0 {
		return
	}
	if len(c.entries) != glyphDataCacheSlots {
		c.entries = make([]glyphDataEntry, glyphDataCacheSlots)
	}
	n := glyphDataSize(data)
	if n > c.budget {
		// Do not evict the old entry that shares this slot for a value that
		// could never be cached.
		return
	}
	slot := &c.entries[glyphDataIndex(id)]
	if slot.valid {
		c.used -= slot.size
		*slot = glyphDataEntry{}
	}
	if c.used < 0 {
		c.used = 0
	}
	if c.used+n > c.budget {
		c.evictFor(n)
	}
	if c.used+n > c.budget {
		return
	}
	*slot = glyphDataEntry{id: id, data: data, size: n, valid: true, hot: true}
	c.used += n
}

func (c *glyphDataCache) evictFor(n int) {
	entries := c.entries
	if len(entries) == 0 {
		return
	}
	for c.used+n > c.budget {
		evicted := false
		sawValid := false
		for range entries {
			if c.hand >= len(entries) {
				c.hand = 0
			}
			slot := &entries[c.hand]
			c.hand++
			if !slot.valid {
				continue
			}
			sawValid = true
			if slot.hot {
				slot.hot = false
				continue
			}
			c.used -= slot.size
			*slot = glyphDataEntry{}
			evicted = true
			break
		}
		if evicted {
			continue
		}
		if !sawValid {
			break
		}
	}
	if c.used < 0 {
		c.used = 0
	}
}

// glyphDataSize estimates the bytes retained by a cached GlyphData value.
// Bitmap data and SVG source usually alias the font mmap; only the decoded
// outline segments and small headers are charged here.
func glyphDataSize(d font.GlyphData) int {
	const header = 32
	switch d := d.(type) {
	case font.GlyphOutline:
		return header + len(d.Segments)*int(unsafe.Sizeof(font.Segment{}))
	case font.GlyphSVG:
		return header*2 + len(d.Outline.Segments)*int(unsafe.Sizeof(font.Segment{}))
	case font.GlyphBitmap:
		return header*2 + len(d.Data)
	default:
		return header
	}
}
