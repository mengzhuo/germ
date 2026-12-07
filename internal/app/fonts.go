package app

import (
	"sort"
	"strings"
)

// fontFamily is one installed family; current marks a configured family
// that enumeration did not return.
type fontFamily struct {
	name      string
	monospace bool
	current   bool
}

// normalizeFonts removes vertical and duplicate families, orders monospace
// families first, and retains an unlisted configured family as current.
func normalizeFonts(found []fontFamily, current string) []fontFamily {
	byName := make(map[string]fontFamily, len(found))
	for _, f := range found {
		f.name = strings.TrimSpace(f.name)
		f.current = false
		if f.name == "" || strings.HasPrefix(f.name, "@") {
			continue
		}
		key := strings.ToLower(f.name)
		if old, ok := byName[key]; ok {
			old.monospace = old.monospace || f.monospace
			byName[key] = old
			continue
		}
		byName[key] = f
	}
	out := make([]fontFamily, 0, len(byName)+1)
	for _, f := range byName {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].monospace != out[j].monospace {
			return out[i].monospace
		}
		a, b := strings.ToLower(out[i].name), strings.ToLower(out[j].name)
		if a != b {
			return a < b
		}
		return out[i].name < out[j].name
	})
	current = strings.TrimSpace(current)
	if current != "" {
		if _, ok := byName[strings.ToLower(current)]; !ok {
			out = append([]fontFamily{{name: current, current: true}}, out...)
		}
	}
	return out
}
