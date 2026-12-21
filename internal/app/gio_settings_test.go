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

func TestGioSettingsSelectCycles(t *testing.T) {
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
	before := st.a.config().Appearance
	gioSettingsFrame(st, r)
	st.settingClick(catID + "\x00" + itemID).Click()
	gioSettingsFrame(st, r)
	after := st.a.config().Appearance
	if before == after {
		t.Fatalf("appearance did not change from %q", before)
	}
}
