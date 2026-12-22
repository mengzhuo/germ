package messages

import (
	"reflect"
	"testing"

	"github.com/mengzhuo/germ/internal/i18n"
	"github.com/mengzhuo/germ/internal/locale"
)

// walkPaths collects every string field of a message tree by its Go path.
func walkPaths(v reflect.Value, prefix string, out map[string]string) {
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Name
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		switch v.Field(i).Kind() {
		case reflect.Struct:
			walkPaths(v.Field(i), path, out)
		case reflect.String:
			out[path] = v.Field(i).String()
		}
	}
}

// TestPOCoversEveryMessage is the quick-add guard: every field in the
// English source must have a PO entry in every language. zh must have a
// non-empty msgstr; en may leave msgstr empty (the source is the translation).
func TestPOCoversEveryMessage(t *testing.T) {
	want := map[string]string{}
	walkPaths(reflect.ValueOf(english), "", want)
	if got := Languages(); !reflect.DeepEqual(got, []string{"en", "zh"}) {
		t.Fatalf("Languages() = %v", got)
	}
	for _, lang := range Languages() {
		data, err := localeFiles.ReadFile("locales/" + lang + ".po")
		if err != nil {
			t.Fatal(err)
		}
		entries, err := i18n.ParsePO(data)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, e := range entries {
			if e.ID == "" {
				continue
			}
			seen[e.Context] = true
			if lang != "en" && e.Str == "" {
				t.Errorf("%s: %s has an empty msgstr", lang, e.Context)
			}
			if got, ok := want[e.Context]; !ok || got != e.ID {
				t.Errorf("%s: msgctxt %q msgid %q does not match English source %q", lang, e.Context, e.ID, got)
			}
		}
		for path := range want {
			if !seen[path] {
				t.Errorf("%s is missing a PO entry for %s", lang, path)
			}
		}
	}
}

func TestForAutoFollowsSystemAndUnknownFallsBack(t *testing.T) {
	if got, want := For("auto"), For(locale.System()); !reflect.DeepEqual(got, want) {
		t.Fatal("messages.For(\"auto\") does not follow locale.System()")
	}
	if got := For("xx"); !reflect.DeepEqual(got, english) {
		t.Fatal("an unknown language must fall back to English")
	}
}
