package i18n

import (
	"testing"
	"testing/fstest"
)

type testMessages struct {
	Title string
	Sub   struct{ Label string }
}

func TestLoadUsesGotextContextsAndFallsBack(t *testing.T) {
	files := fstest.MapFS{
		"locales/en.po": {Data: []byte("msgctxt \"Title\"\nmsgid \"Hello\"\nmsgstr \"\"\n\nmsgctxt \"Sub.Label\"\nmsgid \"Label\"\nmsgstr \"\"\n")},
		"locales/zh.po": {Data: []byte("msgctxt \"Title\"\nmsgid \"Hello\"\nmsgstr \"你好\"\n")},
	}
	got, err := Load[testMessages](files, "locales", testMessages{Title: "Hello", Sub: struct{ Label string }{Label: "Label"}})
	if err != nil {
		t.Fatal(err)
	}
	if got["en"].Title != "Hello" || got["zh"].Title != "你好" {
		t.Fatalf("localized = %+v", got)
	}
	if got["zh"].Sub.Label != "Label" {
		t.Fatalf("missing zh entry did not fall back: %+v", got["zh"].Sub)
	}
}

func TestLoadRejectsStaleSourceAndUnknownContext(t *testing.T) {
	base := testMessages{Title: "Hello"}
	for _, po := range []string{
		"msgctxt \"Title\"\nmsgid \"Old\"\nmsgstr \"旧\"\n",
		"msgctxt \"Missing\"\nmsgid \"Hello\"\nmsgstr \"\"\n",
	} {
		files := fstest.MapFS{"locales/en.po": {Data: []byte(po)}}
		_, err := Load[testMessages](files, "locales", base)
		if err == nil {
			t.Fatalf("Load(%q) succeeded, want a msgctxt error", po)
		}
	}
}
