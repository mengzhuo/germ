package app

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/mengzhuo/germ/internal/config"
)

func actionIDs(actions []menuAction) []string {
	out := make([]string, len(actions))
	for i, action := range actions {
		out[i] = action.id
	}
	return out
}

// TestMenuAllowedForMouseCapture checks whose a secondary click is: the
// program's while it captures the mouse, the window's otherwise, and the
// window's on Shift.
func TestMenuAllowedForMouseCapture(t *testing.T) {
	for _, c := range []struct {
		captured, shift, want bool
	}{
		{false, false, true},
		{false, true, true},
		{true, false, false},
		{true, true, true},
	} {
		if got := menuAllowedFor(c.captured, core.Modifiers{Shift: c.shift}); got != c.want {
			t.Errorf("captured=%v shift=%v: menu allowed %v, want %v", c.captured, c.shift, got, c.want)
		}
	}
}

func TestMenuActionRegistryMatchesConfig(t *testing.T) {
	a := New(Options{Config: config.Default()})
	actions := a.menuActions(&tab{})
	if got, want := actionIDs(actions), config.DefaultMenuItems(); !reflect.DeepEqual(got, want) {
		t.Fatalf("registry IDs = %v, want %v", got, want)
	}
	for _, action := range actions {
		if action.text == "" || action.icon == nil || action.icon() == nil || action.run == nil {
			t.Errorf("action %q is incomplete: %+v", action.id, action)
		}
	}
}

func TestConfiguredMenuActionsHideAndReorder(t *testing.T) {
	a := New(Options{Config: config.Default()})
	all := a.menuActions(&tab{})
	got := configuredMenuActions(all, []string{"settings", "copy", "copy", "unknown", "new-tab"})
	if want := []string{"settings", "copy", "new-tab"}; !reflect.DeepEqual(actionIDs(got), want) {
		t.Fatalf("configured IDs = %v, want %v", actionIDs(got), want)
	}
}

func TestMenuActionShortcutsAndDisabledRules(t *testing.T) {
	a := New(Options{Config: config.Default()})
	byID := make(map[string]menuAction)
	for _, action := range a.menuActions(&tab{}) {
		byID[action.id] = action
	}
	shortcuts := map[string]string{
		"new-tab": "ctrl+shift+t", "close-tab": "ctrl+shift+w",
		"copy": "ctrl+shift+c", "paste": "ctrl+shift+v", "select-all": "",
		"clear": "", "zoom-in": "ctrl+=", "zoom-out": "ctrl+-",
		"zoom-reset": "ctrl+0", "settings": "ctrl+,",
	}
	for id, want := range shortcuts {
		if got := byID[id].shortcut; got != want {
			t.Errorf("%s shortcut = %q, want %q", id, got, want)
		}
	}
	for _, id := range []string{"copy", "paste", "select-all"} {
		if disabled := byID[id].disabled; disabled == nil || !disabled() {
			t.Errorf("%s must be disabled without a terminal selection/reference", id)
		}
	}
}

func TestListMenuChildrenFollowOrderAndGroups(t *testing.T) {
	a := New(Options{Config: config.Default()})
	all := a.menuActions(&tab{})
	actions := configuredMenuActions(all, []string{"new-tab", "close-tab", "copy", "paste", "settings"})
	children := listMenuChildren(actions)
	var kinds []string
	var items []ui.MenuItem
	for _, child := range children {
		switch node := child.(type) {
		case ui.MenuItem:
			kinds = append(kinds, "item")
			items = append(items, node)
		case ui.MenuSeparator:
			kinds = append(kinds, "separator")
		default:
			t.Fatalf("unexpected list child %T", child)
		}
	}
	if want := []string{"item", "item", "separator", "item", "item", "separator", "item"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("list layout = %v, want %v", kinds, want)
	}
	if got, want := items[0].TestID, "germ-menu-new-tab"; got != want {
		t.Fatalf("first test ID = %q, want %q", got, want)
	}
	if len(listMenuChildren(actions[:1])) != 1 {
		t.Fatal("a one-item menu gained a separator")
	}
}

var _ core.Node = ui.MenuItem{}
