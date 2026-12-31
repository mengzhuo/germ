// SPDX-License-Identifier: Unlicense OR MIT

package text

import (
	"testing"

	"github.com/go-text/typesetting/font"
)

func distinctGlyphDataIDs(t *testing.T, n int) []GlyphID {
	t.Helper()
	seen := make(map[int]bool, n)
	ids := make([]GlyphID, 0, n)
	for id := GlyphID(1); len(ids) < n && id < 100000; id++ {
		slot := glyphDataIndex(id)
		if seen[slot] {
			continue
		}
		seen[slot] = true
		ids = append(ids, id)
	}
	if len(ids) < n {
		t.Fatalf("found %d distinct glyph data slots, want %d", len(ids), n)
	}
	return ids
}

func TestGlyphDataCacheBudget(t *testing.T) {
	segment := font.GlyphOutline{Segments: make([]font.Segment, 2)}
	size := glyphDataSize(segment)
	var c glyphDataCache
	c.init(size*2 + size/2)
	ids := distinctGlyphDataIDs(t, 3)

	c.put(ids[0], segment)
	c.put(ids[1], segment)
	if c.used != size*2 {
		t.Fatalf("used = %d, want %d", c.used, size*2)
	}
	if _, ok := c.get(ids[0]); !ok {
		t.Fatal("first glyph was not cached")
	}
	// A third insertion must evict the cold, never-read entry instead of
	// clearing the hot one or the whole table.
	c.put(ids[2], segment)
	if c.used != size*2 {
		t.Fatalf("used after CLOCK eviction = %d, want %d", c.used, size*2)
	}
	if _, ok := c.get(ids[0]); !ok {
		t.Fatal("hot glyph was evicted")
	}
	if _, ok := c.get(ids[1]); ok {
		t.Fatal("cold glyph survived CLOCK eviction")
	}
	if _, ok := c.get(ids[2]); !ok {
		t.Fatal("new glyph was not cached")
	}

	// A value larger than the whole budget is never cached; nil is a valid
	// cached result (a glyph with no content).
	big := font.GlyphOutline{Segments: make([]font.Segment, 64)}
	c.put(ids[0], big)
	if _, ok := c.get(ids[0]); !ok {
		t.Fatal("old hot entry disappeared after oversized put")
	}
	var empty glyphDataCache
	empty.init(64)
	empty.put(ids[1], nil)
	if got, ok := empty.get(ids[1]); !ok || got != nil {
		t.Fatalf("cached nil = %v, %v; want nil, true", got, ok)
	}
}
