package font

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

func loadSharedCacheTestFont(t *testing.T, data []byte) *Font {
	t.Helper()
	ld, err := opentype.NewLoader(opentype.NewSlicedResource(data))
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFont(ld)
	if err != nil {
		t.Fatal(err)
	}
	f.SetGlyphCacheKey("shared-glyph-test#0")
	return f
}

func TestSharedGlyphCacheAcrossFonts(t *testing.T) {
	root := os.Getenv("WINDIR")
	if root == "" {
		root = os.Getenv("SystemRoot")
	}
	data, err := os.ReadFile(filepath.Join(root, "Fonts", "seguisym.ttf"))
	if err != nil {
		t.Skip(err)
	}
	ClearGlyphCache()
	defer ClearGlyphCache()
	f1 := loadSharedCacheTestFont(t, data)
	gid, ok := f1.Cmap.Lookup('A')
	if !ok {
		t.Fatal("seguisym has no A glyph")
	}
	g1, ok := f1.glyphFor(tables.GlyphID(gid))
	if !ok {
		t.Fatal("first font failed to decode A")
	}
	sharedGlyphCache.mu.Lock()
	entries := len(sharedGlyphCache.slots)
	sharedGlyphCache.mu.Unlock()
	if entries != 1 {
		t.Fatalf("shared cache slots = %d, want 1", entries)
	}
	if f1.glyfLazy.shared.index[tables.GlyphID(gid)] == 0 {
		t.Fatal("gid has no direct index entry")
	}

	// A second parse of the same file must share the namespace and reuse the
	// cached glyph without touching its own glyf table.
	f2 := loadSharedCacheTestFont(t, data)
	if f2.glyfLazy.shared != f1.glyfLazy.shared {
		t.Fatal("same font key did not share the direct-index namespace")
	}
	f2.glyfLazy.loca = nil
	g2, ok := f2.glyphFor(tables.GlyphID(gid))
	if !ok || !reflect.DeepEqual(g1, g2) {
		t.Fatalf("second font did not reuse shared glyph (ok=%v)", ok)
	}

	ClearGlyphCache()
	sharedGlyphCache.mu.Lock()
	leftSlots := len(sharedGlyphCache.slots)
	leftFonts := len(sharedGlyphCache.fonts)
	sharedGlyphCache.mu.Unlock()
	if leftSlots != 0 || leftFonts != 0 {
		t.Fatalf("ClearGlyphCache left %d slots, %d fonts", leftSlots, leftFonts)
	}
	if f1.glyfLazy.shared.index[gid] != 0 {
		t.Fatal("ClearGlyphCache left a stale index in the old font namespace")
	}
	f3 := loadSharedCacheTestFont(t, data)
	f3.glyfLazy.loca = nil
	if _, ok := f3.glyphFor(tables.GlyphID(gid)); ok {
		t.Fatal("glyph was still cached after ClearGlyphCache")
	}
}

func TestSharedGlyphCacheRingIsBounded(t *testing.T) {
	ClearGlyphCache()
	defer ClearGlyphCache()
	f := sharedGlyphCache.font("ring-test", sharedGlyphCacheLimit+17)
	for i := 0; i < sharedGlyphCacheLimit+17; i++ {
		sharedGlyphCache.put(f, tables.GlyphID(i), tables.Glyph{})
	}
	sharedGlyphCache.mu.Lock()
	cached := len(sharedGlyphCache.slots)
	first := f.index[0]
	last := f.index[sharedGlyphCacheLimit+16]
	sharedGlyphCache.mu.Unlock()
	if cached != sharedGlyphCacheLimit {
		t.Fatalf("slots=%d, want %d", cached, sharedGlyphCacheLimit)
	}
	if first != 0 {
		t.Fatal("oldest shared glyph index was not cleared")
	}
	if last == 0 {
		t.Fatal("newest shared glyph has no index")
	}
}
