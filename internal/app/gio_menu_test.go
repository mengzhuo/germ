package app

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/unit"
)

func gioMenuFrame(st *gioState, r *input.Router) {
	gtx := layout.Context{Ops: &st.ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(1200, 760)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	st.drawMenu(gtx)
	r.Frame(gtx.Ops)
	gtx.Ops.Reset()
}

func TestGioContextMenuList(t *testing.T) {
	st, r := newGioInputHarness(t)
	st.menuX, st.menuY = 40, 60
	st.openGioMenu()
	if !st.menuOpen || len(st.menuActions) == 0 {
		t.Fatal("openGioMenu did not open the list")
	}
	newTab := -1
	for i, a := range st.menuActions {
		if a.id == "new-tab" {
			newTab = i
		}
	}
	if newTab < 0 {
		t.Fatal("new-tab not present in context menu")
	}
	gioMenuFrame(st, r)
	gioMenuFrame(st, r)
	st.menuClicks[newTab].Click()
	gioMenuFrame(st, r)
	if st.menuOpen {
		t.Fatal("menu stayed open after choosing new-tab")
	}
	if len(st.a.tabs) != 2 {
		t.Fatalf("new-tab menu action created %d tabs", len(st.a.tabs))
	}
}
