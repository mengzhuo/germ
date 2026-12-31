// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"math"
	"testing"

	"gioui.org/internal/f32"
	"gioui.org/internal/ops"
	"gioui.org/op"
)

func opCacheTestKey(i int) opKey {
	return opKey{outline: i%2 == 0, strokeWidth: float32(i), sx: float32(i * 3)}
}

func TestOpCacheFlatIndex(t *testing.T) {
	c := newOpCache()
	for i := 0; i < 600; i++ {
		k := opCacheTestKey(i)
		c.put(k, opCacheValue{bounds: f32.Rectangle{Max: f32.Pt(float32(i), float32(i))}})
	}
	for i := 0; i < 600; i++ {
		v, ok := c.get(opCacheTestKey(i))
		if !ok || v.bounds.Max.X != float32(i) {
			t.Fatalf("entry %d: ok=%v v=%+v", i, ok, v)
		}
	}
	if c.count != 600 {
		t.Fatalf("count = %d, want 600", c.count)
	}
	if c.used >= len(c.index) {
		t.Fatalf("table did not grow: used=%d len=%d", c.used, len(c.index))
	}
	c.frame() // clear keep flags set by the validation lookups
	// Updating a key keeps one entry and new bounds.
	oldLen := len(c.cache)
	c.put(opCacheTestKey(42), opCacheValue{bounds: f32.Rectangle{Max: f32.Pt(999, 999)}})
	if len(c.cache) != oldLen {
		t.Fatalf("update changed cache length %d -> %d", oldLen, len(c.cache))
	}
	if v, _ := c.get(opCacheTestKey(42)); v.bounds.Max.X != 999 {
		t.Fatalf("updated bounds = %v", v.bounds)
	}
	// get marks keep; frame drops everything else and removes its index.
	if _, ok := c.get(opCacheTestKey(42)); !ok {
		t.Fatal("entry 42 missing")
	}
	c.frame()
	if c.count != 1 {
		t.Fatalf("after frame count = %d, want 1", c.count)
	}
	if _, ok := c.get(opCacheTestKey(43)); ok {
		t.Fatal("dropped entry still found")
	}
	if v, ok := c.get(opCacheTestKey(42)); !ok || v.bounds.Max.X != 999 {
		t.Fatalf("kept entry lost after frame: ok=%v v=%+v", ok, v)
	}
	// Reusing freelist slots and tombstone-heavy growth must still find entries.
	for i := 0; i < 800; i++ {
		c.put(opCacheTestKey(10000+i), opCacheValue{})
	}
	for i := 0; i < 800; i++ {
		if _, ok := c.get(opCacheTestKey(10000 + i)); !ok {
			t.Fatalf("new entry %d missing after reuse/growth", i)
		}
	}
	c.release()
	if c.index != nil || c.cache != nil || c.count != 0 || c.used != 0 {
		t.Fatalf("release left cache state: %+v", c)
	}
}

func recordedOpKey(t *testing.T, x int) ops.Key {
	t.Helper()
	var o op.Ops
	op.Offset(image.Pt(x, 0)).Add(&o)
	var r ops.Reader
	r.Reset(&o.Internal)
	e, ok := r.Decode()
	if !ok {
		t.Fatal("no op recorded")
	}
	return e.Key
}

func TestOpCacheKeyHashMatchesEqual(t *testing.T) {
	// -0 and +0 compare equal but have different bit patterns.
	a := opKey{outline: true, strokeWidth: 1, sx: 0, sy: 2, pathContent: true, pathHash: 42}
	b := a
	b.sx = float32(math.Copysign(0, -1))
	if !a.equal(b) {
		t.Fatal("signed zeros should compare equal")
	}
	c := newOpCache()
	c.put(a, opCacheValue{})
	if _, ok := c.get(b); !ok {
		t.Fatal("equal keys with signed zeros hashed differently")
	}

	// Content-addressed path keys ignore the identity of the op that
	// produced the path.
	k1 := recordedOpKey(t, 1)
	k2 := recordedOpKey(t, 2)
	if k1 == k2 {
		t.Fatal("expected distinct op keys")
	}
	p1, p2 := a, a
	p1.Key, p2.Key = k1, k2
	if !p1.equal(p2) {
		t.Fatal("path keys with the same content should be equal")
	}
	c2 := newOpCache()
	c2.put(p1, opCacheValue{})
	if _, ok := c2.get(p2); !ok {
		t.Fatal("equal path keys with different op identities hashed differently")
	}

	// Identity-addressed keys ignore the path content hash.
	i1 := opKey{Key: k1, outline: true, strokeWidth: 1}
	i2 := i1
	i2.pathHash = 99
	if !i1.equal(i2) {
		t.Fatal("identity keys with the same op should be equal")
	}
	c3 := newOpCache()
	c3.put(i1, opCacheValue{})
	if _, ok := c3.get(i2); !ok {
		t.Fatal("equal identity keys with different path hashes hashed differently")
	}
}
