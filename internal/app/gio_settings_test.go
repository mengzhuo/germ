package app

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/unit"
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
	st.settingClick(catID + "\x00" + itemID).Click()
	gioSettingsFrame(st, r)
	p := st.settings.picker
	if p == nil {
		t.Fatal("select click did not open the picker")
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
