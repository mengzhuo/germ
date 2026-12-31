// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"fmt"
	"hash/maphash"

	"gioui.org/internal/f32"
	"gioui.org/internal/ops"
)

type textureCacheKey struct {
	filter byte
	handle any
}

type textureCache struct {
	res map[textureCacheKey]resourceCacheValue
}

type resourceCacheValue struct {
	used     bool
	resource resource
}

// opCache is like a resourceCache but using concrete types and a freelist
// instead of two maps to avoid runtime.mapaccess2 calls. The index is an
// open-addressed flat table: 0 is empty, -1 is a tombstone, and a positive
// value is cache index+1, so a hit never hashes an interface or allocates.
type opCache struct {
	index    []int32
	used     int // occupied slots, including tombstones
	count    int // live entries
	freelist []int
	cache    []opCacheValue
}

type opCacheValue struct {
	data pathData

	bounds f32.Rectangle
	// The fields below are handled by opCache.
	key     opKey
	keep    bool
	indexed bool
}

func newTextureCache() *textureCache {
	return &textureCache{res: make(map[textureCacheKey]resourceCacheValue)}
}

func (r *textureCache) get(key textureCacheKey) (resource, bool) {
	v, exists := r.res[key]
	if !exists {
		return nil, false
	}
	if !v.used {
		v.used = true
		r.res[key] = v
	}
	return v.resource, exists
}

func (r *textureCache) put(key textureCacheKey, val resource) {
	v, exists := r.res[key]
	if exists && v.used {
		panic(fmt.Errorf("key exists, %v", key))
	}
	v.used = true
	v.resource = val
	r.res[key] = v
}

func (r *textureCache) frame() {
	for k, v := range r.res {
		if v.used {
			v.used = false
			r.res[k] = v
		} else {
			delete(r.res, k)
			v.resource.release()
		}
	}
}

func (r *textureCache) release() {
	for _, v := range r.res {
		v.resource.release()
	}
	r.res = nil
}

func newOpCache() *opCache {
	return &opCache{}
}

var opCacheSeed = maphash.MakeSeed()

// hashKey returns a canonical form of k for hashing. equal ignores the op
// identity of content-addressed path keys and the content hash of all other
// keys, so the ignored field is zeroed here.
func (k opKey) hashKey() opKey {
	if k.pathContent {
		k.Key = ops.Key{}
	} else {
		k.pathHash = 0
	}
	return k
}

// cacheHash hashes k using Go equality, including signed zeros, as equal
// requires.
func (k opKey) cacheHash() uint64 {
	return maphash.Comparable(opCacheSeed, k.hashKey())
}

// find returns the live cache index (or -1) and the insertion slot.
func (r *opCache) find(key opKey) (entry, insert int) {
	if len(r.index) == 0 {
		return -1, -1
	}
	mask := uint64(len(r.index) - 1)
	i := int(key.cacheHash() & mask)
	insert = -1
	for {
		v := r.index[i]
		if v == 0 {
			if insert < 0 {
				insert = i
			}
			return -1, insert
		}
		if v == -1 {
			if insert < 0 {
				insert = i
			}
		} else if r.cache[v-1].key.equal(key) {
			return int(v - 1), i
		}
		i = (i + 1) & int(mask)
	}
}

func (r *opCache) rehash(size int) {
	if size < 16 {
		size = 16
	}
	for size&(size-1) != 0 {
		size++
	}
	index := make([]int32, size)
	mask := uint64(size - 1)
	used := 0
	for _, v := range r.index {
		if v <= 0 {
			continue
		}
		i := int(r.cache[v-1].key.cacheHash() & mask)
		for index[i] != 0 {
			i = (i + 1) & int(mask)
		}
		index[i] = v
		used++
	}
	r.index = index
	r.used = used
}

func (r *opCache) get(key opKey) (o opCacheValue, exist bool) {
	entry, _ := r.find(key)
	if entry < 0 {
		return o, false
	}
	r.cache[entry].keep = true
	return r.cache[entry], true
}

func (r *opCache) put(key opKey, val opCacheValue) {
	if len(r.index) == 0 || (r.used+1)*10 > len(r.index)*7 {
		r.rehash(len(r.index) * 2)
	}
	entry, slot := r.find(key)
	val.keep = true
	val.key = key
	val.indexed = true
	if entry >= 0 {
		r.cache[entry] = val
		return
	}
	if slot < 0 {
		// Every slot is occupied: grow once more.
		r.rehash(len(r.index) * 2)
		_, slot = r.find(key)
	}
	if r.index[slot] == 0 {
		r.used++
	}
	i := len(r.cache)
	if n := len(r.freelist); n > 0 {
		i = r.freelist[n-1]
		r.freelist = r.freelist[:n-1]
		r.cache[i] = val
	} else {
		r.cache = append(r.cache, val)
	}
	r.index[slot] = int32(i + 1)
	r.count++
}

func (r *opCache) frame() {
	r.freelist = r.freelist[:0]
	for i := range r.cache {
		v := &r.cache[i]
		if v.keep {
			v.keep = false
			continue
		}
		if v.data.data != nil {
			v.data.release()
			v.data.data = nil
		}
		if v.indexed {
			entry, slot := r.find(v.key)
			if entry == i {
				r.index[slot] = -1
				r.count--
			}
			v.indexed = false
		}
		r.freelist = append(r.freelist, i)
	}
	if r.count == 0 {
		for i := range r.index {
			r.index[i] = 0
		}
		r.used = 0
	}
}

func (r *opCache) release() {
	for i := range r.cache {
		r.cache[i].keep = false
	}
	r.frame()
	r.index = nil
	r.used = 0
	r.count = 0
	r.freelist = nil
	r.cache = nil
}
