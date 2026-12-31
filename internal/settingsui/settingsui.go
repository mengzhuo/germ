// Package settingsui is Germ's own settings metadata model: categories,
// groups, rows and the small control descriptors the Gio dialog draws.
// It has no rendering dependency.
package settingsui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type SettingsCategory struct {
	ID, Title, Section, Description string
	TitleFunc                       func() string
	Groups                          []SettingsGroup
}

type SettingsGroup struct {
	ID, Title string
	TitleFunc func() string
	Items     []SettingsItem
}

type SettingsItem struct {
	ID, Title, Description string
	Keywords               []string
	Control                any
	Stacked                bool
	Content                any
}

type SettingsResult struct{ Category, Group, Item int }

// SearchSettings returns the items, in order, whose category, group, title,
// description and keywords hold every whitespace-separated term of query.
func SearchSettings(categories []SettingsCategory, query string) []SettingsResult {
	terms := strings.Fields(strings.ToLower(query))
	var results []SettingsResult
	for ci, category := range categories {
		cTitle := category.Title
		if category.TitleFunc != nil {
			cTitle = category.TitleFunc()
		}
		if len(terms) == 0 {
			for gi, group := range category.Groups {
				for ii := range group.Items {
					results = append(results, SettingsResult{ci, gi, ii})
				}
			}
			continue
		}
		for gi, group := range category.Groups {
			gTitle := group.Title
			if group.TitleFunc != nil {
				gTitle = group.TitleFunc()
			}
			for ii, item := range group.Items {
				haystack := strings.ToLower(strings.Join([]string{cTitle, category.Section,
					category.Description, gTitle, item.Title, item.Description,
					strings.Join(item.Keywords, " ")}, " "))
				match := true
				for _, term := range terms {
					if !strings.Contains(haystack, term) {
						match = false
						break
					}
				}
				if match {
					results = append(results, SettingsResult{ci, gi, ii})
				}
			}
		}
	}
	return results
}

type Option[T comparable] struct {
	Value     T
	Label     string
	LabelFunc func() string
	Group     string
	Disabled  func() bool
}

type Select[T comparable] struct {
	Options           []Option[T]
	OptionsFunc       func() []Option[T]
	Value             func() T
	OnChange          func(T)
	Placeholder       string
	Searchable        bool
	SearchPlaceholder string
	Empty             string
	OnClear           func()
	Disabled          func() bool
	Label             string
	TestID            string
}

type Switch struct {
	Checked  func() bool
	OnChange func(bool)
	Label    string
	TestID   string
	Disabled func() bool
}

type NumberInput struct {
	Value    func() float64
	OnChange func(float64)
	Min, Max float64
	Step     float64
	Format   func(float64) string
	Parse    func(string) (float64, bool)
	NoSnap   bool
	Label    string
	TestID   string
	Disabled func() bool
}

type Slider struct {
	Value          func() float64
	OnChange       func(float64)
	Min, Max, Step float64
	MinFunc        func() float64
	MaxFunc        func() float64
	StepFunc       func() float64
	ValueText      func(float64) string
	Disabled       func() bool
	Label          string
	TestID         string
}

type Input struct {
	Value       func() string
	OnChange    func(string)
	Placeholder string
	Masked      bool
	Disabled    func() bool
	Label       string
	TestID      string
}

type Button struct {
	Text     string
	TextFunc func() string
	Disabled func() bool
	OnPress  func()
	Label    string
	TestID   string
	Icon     any
}

type Link struct {
	Text     string
	Href     string
	OnPress  func()
	Disabled func() bool
	Label    string
	TestID   string
}

// Collapsible carries a title plus the text it reveals; the Gio dialog
// keeps the expanded state itself.
type Collapsible struct {
	Text   string
	Body   string
	TestID string
}

// Text is a read-only value shown at the right of a settings row.
type Text struct {
	Content     string
	ContentFunc func() string
	TestID      string
}

// Color is RRGGBBAA, the layout the terminal theme code uses as well.
type Color uint32

func RGB(hex uint32) Color { return Color(hex<<8 | 0xff) }

func RGBA(hex uint32, alpha float32) Color {
	a := uint32(math.Round(float64(min(max(alpha, 0), 1)) * 255))
	return Color(hex<<8 | a)
}

func (c Color) Components() (r, g, b, a float64) {
	return float64(c>>24&0xff) / 255, float64(c>>16&0xff) / 255,
		float64(c>>8&0xff) / 255, float64(c&0xff) / 255
}

func (c Color) Faded(f float32) Color {
	a := uint32(float32(c&0xff)*min(max(f, 0), 1) + 0.5)
	return c&^0xff | Color(a)
}

// ParseColor accepts #RGB, #RRGGBB (with or without #) and CSS rgb(...) forms.
func ParseColor(s string) (Color, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty color")
	}
	if len(s) == 3 || len(s) == 6 {
		v, err := strconv.ParseUint(s, 16, 32)
		if err == nil {
			if len(s) == 3 {
				r, g, b := (v>>8)&0xf, (v>>4)&0xf, v&0xf
				return RGB(uint32(r<<20 | r<<16 | g<<12 | g<<8 | b<<4 | b)), nil
			}
			return RGB(uint32(v)), nil
		}
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) == 3 {
			v, err := strconv.ParseUint(hex, 16, 32)
			if err == nil {
				r, g, b := (v>>8)&0xf, (v>>4)&0xf, v&0xf
				return RGB(uint32(r<<20 | r<<16 | g<<12 | g<<8 | b<<4 | b)), nil
			}
		}
		if len(hex) == 6 {
			v, err := strconv.ParseUint(hex, 16, 32)
			if err == nil {
				return RGB(uint32(v)), nil
			}
		}
	}
	if rgb, ok := parseRGBFunc(s); ok {
		return rgb, nil
	}
	return 0, fmt.Errorf("invalid color %q", s)
}

// parseRGBFunc accepts CSS rgb(r,g,b) and rgba(r,g,b,a) with 0-255 channels
// and an alpha either in 0-1 or 0-255.
func parseRGBFunc(s string) (Color, bool) {
	lower := strings.ToLower(strings.TrimSpace(s))
	var body string
	switch {
	case strings.HasPrefix(lower, "rgb("):
		body = strings.TrimSuffix(strings.TrimPrefix(lower, "rgb("), ")")
	case strings.HasPrefix(lower, "rgba("):
		body = strings.TrimSuffix(strings.TrimPrefix(lower, "rgba("), ")")
	default:
		return 0, false
	}
	parts := strings.Split(body, ",")
	if len(parts) != 3 && len(parts) != 4 {
		return 0, false
	}
	channels := make([]uint32, 3)
	for i := range 3 {
		v, err := strconv.ParseUint(strings.TrimSpace(parts[i]), 10, 8)
		if err != nil {
			return 0, false
		}
		channels[i] = uint32(v)
	}
	alpha := uint32(255)
	if len(parts) == 4 {
		text := strings.TrimSpace(parts[3])
		if f, err := strconv.ParseFloat(text, 64); err == nil && f >= 0 && f <= 1 {
			alpha = uint32(f*255 + 0.5)
		} else if v, err := strconv.ParseUint(text, 10, 8); err == nil {
			alpha = uint32(v)
		} else {
			return 0, false
		}
	}
	return Color(channels[0]<<24 | channels[1]<<16 | channels[2]<<8 | alpha), true
}
