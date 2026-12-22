// Package i18n reads gettext PO files into typed message structs.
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
	"strconv"
	"strings"
)

// Entry is one gettext message. Context is the Go field path; a header entry
// with empty ID is ignored by Apply.
type Entry struct {
	Context string
	ID      string
	Str     string
}

// Load reads every <dir>/*.po file, validates each entry against base and
// returns the localized structs keyed by language code.
func Load[T any](files fs.FS, dir string, base T) (map[string]T, error) {
	paths, err := fs.Glob(files, path.Join(dir, "*.po"))
	if err != nil {
		return nil, fmt.Errorf("i18n: %w", err)
	}
	values := make(map[string]T, len(paths))
	for _, p := range paths {
		data, err := fs.ReadFile(files, p)
		if err != nil {
			return nil, fmt.Errorf("i18n: %w", err)
		}
		entries, err := ParsePO(data)
		if err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", p, err)
		}
		v := base
		if err := Apply(&v, entries); err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", p, err)
		}
		values[strings.TrimSuffix(path.Base(p), ".po")] = v
	}
	return values, nil
}

// Apply sets the translated strings on dst (a pointer to a message struct).
// msgctxt is a dot-separated exported field path. A non-empty msgstr whose
// msgid differs from the current source text is an error: the .po file is
// stale after an English wording change. An empty msgstr means untranslated
// and leaves the English text in place.
func Apply(dst any, entries []Entry) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("Apply needs a pointer to a message struct")
	}
	root := v.Elem()
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.ID == "" { // PO header entry
			continue
		}
		if e.Context == "" {
			return fmt.Errorf("entry %q has no msgctxt field path", e.ID)
		}
		if seen[e.Context] {
			return fmt.Errorf("duplicate msgctxt %q", e.Context)
		}
		seen[e.Context] = true
		f := root
		for _, name := range strings.Split(e.Context, ".") {
			if f.Kind() != reflect.Struct {
				return fmt.Errorf("msgctxt %q passes through a non-struct field %q", e.Context, name)
			}
			f = f.FieldByName(name)
			if !f.IsValid() {
				return fmt.Errorf("msgctxt %q: unknown Go field %q", e.Context, name)
			}
		}
		if f.Kind() != reflect.String || !f.CanSet() {
			return fmt.Errorf("msgctxt %q is not a settable string field", e.Context)
		}
		if f.String() != e.ID {
			return fmt.Errorf("msgctxt %q: msgid %q does not match source %q", e.Context, e.ID, f.String())
		}
		if e.Str != "" {
			f.SetString(e.Str)
		}
	}
	return nil
}

// ParsePO parses the gettext subset Germ uses: comments, msgctxt, msgid,
// msgstr and quoted continuation lines. It supports C-style escapes through
// strconv.Unquote and rejects malformed lines with their line number.
func ParsePO(data []byte) ([]Entry, error) {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var out []Entry
	var cur Entry
	var field *string
	had := false
	flush := func() {
		if had {
			out = append(out, cur)
		}
		cur = Entry{}
		field = nil
		had = false
	}
	for n, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if line[0] == '"' {
			if field == nil {
				return nil, fmt.Errorf("line %d: quoted continuation without a field", n+1)
			}
			val, err := parsePOString(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", n+1, err)
			}
			*field += val
			continue
		}
		i := strings.IndexAny(line, " \t")
		if i < 0 {
			return nil, fmt.Errorf("line %d: missing argument", n+1)
		}
		key, rest := line[:i], strings.TrimSpace(line[i+1:])
		switch key {
		case "msgctxt", "msgid", "msgstr":
		default:
			return nil, fmt.Errorf("line %d: unknown keyword %q", n+1, key)
		}
		val, err := parsePOString(rest)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		had = true
		switch key {
		case "msgctxt":
			cur.Context, field = val, &cur.Context
		case "msgid":
			cur.ID, field = val, &cur.ID
		case "msgstr":
			cur.Str, field = val, &cur.Str
		}
	}
	flush()
	return out, nil
}

func parsePOString(src string) (string, error) {
	var b strings.Builder
	for {
		src = strings.TrimSpace(src)
		if src == "" {
			return b.String(), nil
		}
		if src[0] != '"' {
			return "", fmt.Errorf("expected quoted string, got %q", src)
		}
		i := 1
		for i < len(src) {
			if src[i] == '\\' {
				i += 2
				continue
			}
			if src[i] == '"' {
				break
			}
			i++
		}
		if i >= len(src) {
			return "", fmt.Errorf("unterminated quoted string")
		}
		v, err := strconv.Unquote(src[:i+1])
		if err != nil {
			return "", err
		}
		b.WriteString(v)
		src = src[i+1:]
	}
}
