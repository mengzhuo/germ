// SPDX-License-Identifier: Unlicense OR MIT

package text

import "testing"

// distinctGlyphKeys returns n cache keys mapped to different direct-mapped
// slots, so the test does not depend on the random maphash seed.
func distinctGlyphKeys(t *testing.T, c *glyphLRU[int], n int) []uint64 {
	t.Helper()
	seen := make(map[int]bool, n)
	keys := make([]uint64, 0, n)
	for k := uint64(0); len(keys) < n && k < 100000; k++ {
		slot := c.cache.index(k)
		if seen[slot] {
			continue
		}
		seen[slot] = true
		keys = append(keys, k)
	}
	if len(keys) < n {
		t.Fatalf("found %d distinct cache slots, want %d", len(keys), n)
	}
	return keys
}

func TestGlyphLRUByteBudget(t *testing.T) {
	c := &glyphLRU[int]{
		weight: func(v int) int { return v },
		budget: 10,
	}
	keys := distinctGlyphKeys(t, c, 3)
	var glyphs []Glyph
	get := func(key uint64) (int, bool) { return c.Get(key, glyphs) }

	c.Put(keys[0], glyphs, 4)
	c.Put(keys[1], glyphs, 4)
	if c.used != 8 {
		t.Fatalf("used = %d, want 8", c.used)
	}
	if v, ok := get(keys[0]); !ok || v != 4 {
		t.Fatalf("key0 = %v, %v; want 4, true", v, ok)
	}

	// Replacing a key must not charge its bytes twice.
	c.Put(keys[0], glyphs, 4)
	if c.used != 8 {
		t.Fatalf("used after replace = %d, want 8", c.used)
	}

	c.Put(keys[0], glyphs, 6)
	if c.used != 10 {
		t.Fatalf("used after grow = %d, want 10", c.used)
	}
	if v, ok := get(keys[0]); !ok || v != 6 {
		t.Fatalf("key0 after grow = %v, %v; want 6, true", v, ok)
	}

	// Exceeding the budget CLOCK-evicts a cold entry rather than clearing
	// the whole cache. Simulate a previous sweep clearing key1's reference
	// bit; key0 is hot from the replacement and read above.
	c.cache.slots[c.cache.index(keys[1])].hot = false
	c.Put(keys[2], glyphs, 2)
	if c.used != 8 {
		t.Fatalf("used after eviction = %d, want 8", c.used)
	}
	if v, ok := get(keys[0]); !ok || v != 6 {
		t.Fatalf("hot key0 = %v, %v; want 6, true", v, ok)
	}
	if _, ok := get(keys[1]); ok {
		t.Fatal("cold key1 survived CLOCK eviction")
	}
	if v, ok := get(keys[2]); !ok || v != 2 {
		t.Fatalf("key2 = %v, %v; want 2, true", v, ok)
	}

	// A value larger than the whole budget is never cached.
	big := &glyphLRU[int]{
		weight: func(v int) int { return v },
		budget: 5,
	}
	big.Put(keys[0], glyphs, 6)
	if big.used != 0 {
		t.Fatalf("used for oversized value = %d, want 0", big.used)
	}
	if _, ok := big.Get(keys[0], glyphs); ok {
		t.Fatal("oversized value was cached")
	}
}
