package messages

import (
	"reflect"
	"testing"

	"github.com/leonelquinteros/gotext"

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
// English source must have a PO translation entry in every language. zh must
// have a non-empty msgstr; en may leave msgstr empty (the source is the
// translation). gotext does the actual PO parsing here.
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
		po := gotext.NewPo()
		po.Parse(data)
		contexts := po.GetDomain().GetCtxTranslations()
		if len(contexts) != len(want) {
			t.Errorf("%s has %d contexts, want %d", lang, len(contexts), len(want))
		}
		for path, src := range want {
			translations := contexts[path]
			tr := translations[src]
			if tr == nil {
				t.Errorf("%s is missing msgctxt %q msgid %q", lang, path, src)
				continue
			}
			if lang != "en" && tr.Trs[0] == "" {
				t.Errorf("%s: %s has an empty msgstr", lang, path)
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
