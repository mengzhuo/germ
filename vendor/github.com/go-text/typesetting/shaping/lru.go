package shaping

import (
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/harfbuzz"
)

// adjust the cache size of the zero value, used by default
// in [HarfbuzzShaper]
const defaultFontCacheSize = 32

type fontEntry struct {
	key *font.Font
	v   *harfbuzz.Font
}

// fontLRU is a tiny least-recently-used cache for harfbuzz fonts built from
// font.Fonts. The default capacity is 32, so an ordered slot array with
// linear pointer compare is cheaper than a map plus linked-list nodes and
// allocates no per-insert entry.
type fontLRU struct {
	entries []fontEntry

	// the actual cache size is [maxSizeOffset] + [defaultFontCacheSize]
	maxSizeOffset int
}

func (l *fontLRU) limit() int {
	n := defaultFontCacheSize + l.maxSizeOffset
	if n < 1 {
		return 1
	}
	return n
}

// moveToBack moves entry i to the most-recently-used end.
func (l *fontLRU) moveToBack(i int) {
	e := l.entries[i]
	copy(l.entries[i:], l.entries[i+1:])
	l.entries[len(l.entries)-1] = e
}

// Get fetches the value associated with the given key, if any.
func (l *fontLRU) Get(k *font.Font) (*harfbuzz.Font, bool) {
	for i := range l.entries {
		if l.entries[i].key == k {
			l.moveToBack(i)
			return l.entries[len(l.entries)-1].v, true
		}
	}
	return nil, false
}

// Put inserts the given value with the given key, evicting the oldest entry
// when the slot array is full.
func (l *fontLRU) Put(k *font.Font, v *harfbuzz.Font) {
	for i := range l.entries {
		if l.entries[i].key == k {
			l.entries[i].v = v
			l.moveToBack(i)
			return
		}
	}
	if len(l.entries) >= l.limit() {
		copy(l.entries, l.entries[1:])
		l.entries[len(l.entries)-1] = fontEntry{key: k, v: v}
		return
	}
	l.entries = append(l.entries, fontEntry{key: k, v: v})
}
