package app

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/messages"
)

func gioSettingsFrame(st *gioState, r *input.Router) {
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(1200, 760)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	st.drawGioSettings(gtx)
	r.Frame(gtx.Ops)
	gtx.Ops.Reset()
}

func TestGioSettingsDrawsEveryCategory(t *testing.T) {
	st, r := newGioInputHarness(t)
	st.openGioSettings()
	if st.settings == nil || len(st.settings.cats) == 0 {
		t.Fatal("settings did not open")
	}
	for i := range st.settings.cats {
		st.settings.category = i
		st.settings.scroll = 0
		gioSettingsFrame(st, r)
		gioSettingsFrame(st, r)
	}
	st.settingClick("close").Click()
	gioSettingsFrame(st, r)
	if st.settings != nil {
		t.Fatal("close did not close settings")
	}
}

func TestGioSettingsSelectOpensPickerAndChooses(t *testing.T) {
	st, r := newGioInputHarness(t)
	st.openGioSettings()
	var itemID, catID string
	for _, cat := range st.settings.cats {
		for _, g := range cat.Groups {
			for _, it := range g.Items {
				if it.ID == "appearance" {
					itemID, catID = it.ID, cat.ID
				}
			}
		}
	}
	if itemID == "" {
		t.Fatal("appearance setting not found")
	}
	for i, cat := range st.settings.cats {
		if cat.ID == catID {
			st.settings.category = i
		}
	}
	gioSettingsFrame(st, r)
	key := catID + "\x00" + itemID
	st.settingClick(key).Click()
	gioSettingsFrame(st, r)
	p := st.settings.picker
	if p == nil {
		t.Fatal("select click did not open the picker")
	}
	if p.anchor.Empty() || p.rect.Empty() {
		t.Fatalf("dropdown has no anchor/rect: anchor=%v rect=%v", p.anchor, p.rect)
	}
	if p.rect.Min.Y < p.anchor.Max.Y {
		t.Fatalf("dropdown was not anchored below its field: anchor=%v rect=%v", p.anchor, p.rect)
	}
	if p.rect.Min.X < p.anchor.Min.X || p.rect.Max.X > p.anchor.Max.X+200 {
		t.Fatalf("dropdown is not aligned to its field: anchor=%v rect=%v", p.anchor, p.rect)
	}
	// A click outside the dropdown only closes it; the settings stay open.
	p.scrim.Click()
	gioSettingsFrame(st, r)
	if st.settings == nil {
		t.Fatal("outside click closed the whole settings dialog")
	}
	if st.settings.picker != nil {
		t.Fatal("outside click did not close the dropdown")
	}
	// Open it again from the field and choose an option.
	st.settingClick(key).Click()
	gioSettingsFrame(st, r)
	p = st.settings.picker
	if p == nil {
		t.Fatal("select click did not reopen the picker")
	}
	target := -1
	for i, o := range p.options {
		if o.Value == "light" {
			target = i
		}
	}
	if target < 0 {
		t.Fatal("no light option")
	}
	if target >= len(p.rowClicks) {
		t.Fatalf("picker rendered %d rows, need %d", len(p.rowClicks), target+1)
	}
	p.rowClicks[target].Click()
	gioSettingsFrame(st, r)
	if got := st.a.config().Appearance; got != "light" {
		t.Fatalf("appearance = %q, want light", got)
	}
	if st.settings.picker != nil {
		t.Fatal("picker stayed open after choosing an option")
	}
}

func TestGioPickerBoundsAnchorsBelowAndFlipsAbove(t *testing.T) {
	const gap, margin = 4, 8
	max := image.Pt(1200, 760)
	anchor := image.Rect(700, 200, 960, 232)
	below := gioPickerBounds(anchor, 260, 200, max, gap, margin)
	if below.Min.Y != anchor.Max.Y+gap || below.Min.X != anchor.Min.X {
		t.Fatalf("dropdown below = %v, want anchored to %v", below, anchor)
	}
	if below.Max.X > max.X-margin || below.Max.Y > max.Y-margin {
		t.Fatalf("dropdown leaves the window: %v", below)
	}
	// Near the bottom there is more room above: the list opens upward.
	bottomAnchor := image.Rect(700, 690, 960, 722)
	above := gioPickerBounds(bottomAnchor, 260, 200, max, gap, margin)
	if above.Max.Y != bottomAnchor.Min.Y-gap {
		t.Fatalf("dropdown at the bottom = %v, want exactly above %v", above, bottomAnchor)
	}
	if above.Min.X < margin || above.Max.X > max.X-margin {
		t.Fatalf("above dropdown leaves the window horizontally: %v", above)
	}
	// A wide anchor is clamped inside the window rather than overflowing.
	right := gioPickerBounds(image.Rect(1100, 100, 1360, 132), 260, 100, max, gap, margin)
	if right.Max.X > max.X-margin || right.Min.X < margin {
		t.Fatalf("right-edge dropdown leaves the window: %v", right)
	}
}

// TestGioSettingsLanguageSwitchRebuildsLabels is the regression for a language
// change only translating labels that called messages() live: the cached
// category/item metadata must also be rebuilt, while the selected category
// stays put and an old-language search/picker is discarded.
func TestGioSettingsLanguageSwitchRebuildsLabels(t *testing.T) {
	st, r := newGioInputHarness(t)
	st.a.updateConfig(func(c *config.Config) { c.Lang = "zh" })
	st.openGioSettings()
	aboutIndex := -1
	for i, cat := range st.settings.cats {
		if cat.ID == "about" {
			aboutIndex = i
		}
	}
	if aboutIndex < 0 {
		t.Fatal("about category missing")
	}
	st.settings.category = aboutIndex
	st.settings.query = "语言"
	st.settings.search.SetText("语言")
	gioSettingsFrame(st, r)
	if got, want := st.settings.cats[aboutIndex].Title, messages.For("zh").Settings.CatAbout; got != want {
		t.Fatalf("before switch: about title = %q, want %q", got, want)
	}
	st.a.updateConfig(func(c *config.Config) { c.Lang = "en" })
	gioSettingsFrame(st, r)
	if len(st.settings.cats) == 0 {
		t.Fatal("language switch emptied settings categories")
	}
	if got, want := st.settings.cats[st.settings.category].ID, "about"; got != want {
		t.Fatalf("selected category after switch = %q, want %q", got, want)
	}
	if got, want := st.settings.cats[st.settings.category].Title, messages.For("en").Settings.CatAbout; got != want {
		t.Fatalf("about title after switch = %q, want %q", got, want)
	}
	foundLanguage := false
	for _, cat := range st.settings.cats {
		for _, g := range cat.Groups {
			for _, it := range g.Items {
				if it.ID == "language" {
					foundLanguage = it.Title == messages.For("en").Settings.Language
				}
			}
		}
	}
	if !foundLanguage {
		t.Fatal("language item label was not rebuilt in English")
	}
	if st.settings.query != "" || st.settings.search.Text() != "" {
		t.Fatalf("old-language query survived switch: %q / %q", st.settings.query, st.settings.search.Text())
	}
}
