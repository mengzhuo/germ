package fontscan

import (
	"hash/maphash"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
)

// runeLRUEntry holds a single key-value pair for the direct-mapped rune cache.
type runeLRUEntry struct {
	key      runeLRUKey
	families []string
	v        *font.Face
}

type runeLRUKey struct {
	familiesHash uint64
	s            language.Script
	aspect       font.Aspect
	r            rune
}

// runeLRU is a fixed-size direct-mapped cache for font faces supporting a
// rune. It avoids the former map+linked-list entry allocation on every miss;
// a hash collision only causes a miss and recomputation. The stored family
// list is still compared exactly, since familiesHash alone is not collision-proof.
type runeLRU struct {
	entries []runeLRUEntry
	maxSize int
	seed    maphash.Seed
}

func (l *runeLRU) Clear() {
	if l.maxSize <= 0 {
		l.maxSize = 1
	}
	l.seed = maphash.MakeSeed()
	l.entries = make([]runeLRUEntry, l.maxSize)
}

func (l *runeLRU) init() {
	if len(l.entries) == 0 || len(l.entries) != l.maxSize {
		l.Clear()
	}
}

func (l *runeLRU) KeyFor(q Query, s language.Script, r rune) runeLRUKey {
	l.init()
	var h maphash.Hash
	h.SetSeed(l.seed)
	for _, s := range q.Families {
		h.WriteString(s)
	}
	return runeLRUKey{
		familiesHash: h.Sum64(),
		s:            s,
		aspect:       q.Aspect,
		r:            r,
	}
}

func familiesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (l *runeLRU) Get(k runeLRUKey, q Query) (*font.Face, bool) {
	l.init()
	slot := &l.entries[int(maphash.Comparable(l.seed, k)%uint64(len(l.entries)))]
	if slot.v == nil || slot.key != k || !familiesEqual(slot.families, q.Families) {
		return nil, false
	}
	return slot.v, true
}

func (l *runeLRU) Put(k runeLRUKey, q Query, v *font.Face) {
	l.init()
	slot := &l.entries[int(maphash.Comparable(l.seed, k)%uint64(len(l.entries)))]
	slot.key = k
	slot.v = v
	slot.families = append(slot.families[:0], q.Families...)
}
