package shaping

import (
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/harfbuzz"
)

func TestFontLRUSlotsAreRecencyOrdered(t *testing.T) {
	var l fontLRU
	l.maxSizeOffset = 2 - defaultFontCacheSize // capacity 2
	a, b, c := new(font.Font), new(font.Font), new(font.Font)
	fa, fb, fc := new(harfbuzz.Font), new(harfbuzz.Font), new(harfbuzz.Font)
	l.Put(a, fa)
	l.Put(b, fb)
	if got, ok := l.Get(a); !ok || got != fa {
		t.Fatal("a miss")
	}
	l.Put(c, fc) // b is now least recent and is evicted
	if _, ok := l.Get(b); ok {
		t.Fatal("b was not evicted")
	}
	if got, ok := l.Get(a); !ok || got != fa {
		t.Fatal("a lost")
	}
	if got, ok := l.Get(c); !ok || got != fc {
		t.Fatal("c lost")
	}
	if len(l.entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(l.entries))
	}
}
