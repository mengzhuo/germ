package i18n

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

type testMessages struct {
	Title string
	Sub   struct{ Label string }
}

func TestParsePOAndFallback(t *testing.T) {
	po := "# comment\nmsgid \"\"\nmsgstr \"\"\n\"Language: zh\\n\"\n\n" +
		"msgctxt \"Title\"\nmsgid \"Hello\"\nmsgstr \"你好\"\n\n" +
		"msgctxt \"Sub.Label\"\nmsgid \"A long \"\n\"label\"\nmsgstr \"一个\"\n\"标签\"\n"
	entries, err := ParsePO([]byte(po))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[1].Context != "Title" || entries[1].Str != "你好" || entries[2].ID != "A long label" || entries[2].Str != "一个标签" {
		t.Fatalf("entries = %+v", entries)
	}
	files := fstest.MapFS{
		"locales/en.po": {Data: []byte("msgctxt \"Title\"\nmsgid \"Hello\"\nmsgstr \"\"\n\nmsgctxt \"Sub.Label\"\nmsgid \"Label\"\nmsgstr \"\"\n")},
		"locales/zh.po": {Data: []byte("msgctxt \"Title\"\nmsgid \"Hello\"\nmsgstr \"你好\"\n")},
	}
	got, err := Load[testMessages](files, "locales", testMessages{Title: "Hello", Sub: struct{ Label string }{Label: "Label"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got["en"].Title, "Hello") || got["zh"].Title != "你好" {
		t.Fatalf("localized = %+v", got)
	}
	if got["zh"].Sub.Label != "Label" {
		t.Fatalf("missing zh entry did not fall back: %+v", got["zh"].Sub)
	}
}

func TestPORejectsStaleSourceAndUnknownField(t *testing.T) {
	base := testMessages{Title: "Hello"}
	for _, po := range []string{
		"msgctxt \"Title\"\nmsgid \"Old\"\nmsgstr \"旧\"\n",
		"msgctxt \"Missing\"\nmsgid \"Hello\"\nmsgstr \"\"\n",
	} {
		files := fstest.MapFS{"locales/en.po": {Data: []byte(po)}}
		_, err := Load[testMessages](files, "locales", base)
		if err == nil || !strings.Contains(err.Error(), "msgctxt") {
			t.Fatalf("Load(%q) = %v, want a msgctxt error", po, err)
		}
	}
}
