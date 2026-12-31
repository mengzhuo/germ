package fontscan

import (
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
)

func TestRuneLRUDirectMapped(t *testing.T) {
	var l runeLRU
	l.maxSize = 64
	q := Query{Families: []string{"Some", "Font"}}
	face := new(font.Face)
	k := l.KeyFor(q, language.Latin, 'A')
	l.Put(k, q, face)
	if got, ok := l.Get(k, q); !ok || got != face {
		fatalRun(t, "round trip failed")
	}
	if _, ok := l.Get(k, Query{Families: []string{"Other"}}); ok {
		fatalRun(t, "different families matched")
	}
	if len(l.entries) != 64 {
		fatalRun(t, "entries did not use maxSize")
	}
	// Clear drops all entries and reinitializes the same fixed capacity.
	l.Clear()
	if _, ok := l.Get(k, q); ok {
		fatalRun(t, "entry survived Clear")
	}
	if len(l.entries) != 64 {
		fatalRun(t, "Clear changed capacity")
	}
}

func fatalRun(t *testing.T, msg string) {
	t.Helper()
	t.Fatal(msg)
}
