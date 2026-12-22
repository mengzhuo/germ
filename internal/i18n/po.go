// Package i18n loads gettext PO locales into typed message structs using
// github.com/leonelquinteros/gotext for the actual PO parsing and context
// lookup.
//
// A PO entry uses msgctxt as the Go field path (for example
// "Settings.Language"), msgid as the English source text, and msgstr as the
// translation. An empty msgstr keeps the source text. Missing fields keep the
// fallback language, so adding one translatable string is a struct field plus
// one entry per .po file. Adding a language is another locales/<lang>.po.
package i18n

import (
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"strings"

	"github.com/leonelquinteros/gotext"
)

// Load reads every <dir>/*.po via gotext, applies its msgctxt translations to
// copies of base, and returns the localized structs keyed by language code.
// It rejects unknown msgctxt fields and stale msgid values, so a renamed
// English source cannot silently lose its translation.
func Load[T any](files fs.FS, dir string, base T) (map[string]T, error) {
	paths, err := fs.Glob(files, path.Join(dir, "*.po"))
	if err != nil {
		return nil, fmt.Errorf("i18n: %w", err)
	}
	expected := make(map[string]string)
	if err := walkFields(reflect.ValueOf(base), "", func(path, src string) { expected[path] = src }); err != nil {
		return nil, err
	}
	values := make(map[string]T, len(paths))
	for _, p := range paths {
		data, err := fs.ReadFile(files, p)
		if err != nil {
			return nil, fmt.Errorf("i18n: %w", err)
		}
		po := gotext.NewPo()
		po.Parse(data)
		for ctx, translations := range po.GetDomain().GetCtxTranslations() {
			if ctx == "" { // PO file header
				continue
			}
			src, ok := expected[ctx]
			if !ok {
				return nil, fmt.Errorf("i18n: %s: unknown msgctxt %q", p, ctx)
			}
			for id := range translations {
				if id != src {
					return nil, fmt.Errorf("i18n: %s: msgctxt %q has stale msgid %q, want %q", p, ctx, id, src)
				}
			}
		}
		v := base
		if err := apply(&v, po, expected); err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", p, err)
		}
		values[strings.TrimSuffix(path.Base(p), ".po")] = v
	}
	return values, nil
}

func apply(dst any, po *gotext.Po, expected map[string]string) error {
	root := reflect.ValueOf(dst).Elem()
	return walkFields(root, "", func(path, src string) {
		f := fieldByPath(root, path)
		f.SetString(po.GetC(src, path))
	})
}

func walkFields(v reflect.Value, prefix string, fn func(path, src string)) error {
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Name
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		switch v.Field(i).Kind() {
		case reflect.Struct:
			if err := walkFields(v.Field(i), path, fn); err != nil {
				return err
			}
		case reflect.String:
			fn(path, v.Field(i).String())
		}
	}
	return nil
}

func fieldByPath(v reflect.Value, path string) reflect.Value {
	for _, name := range strings.Split(path, ".") {
		v = v.FieldByName(name)
	}
	return v
}
