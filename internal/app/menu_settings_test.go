package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/mengzhuo/germ/internal/config"
)

func TestMenuSettingsStyleSizeAndPersistence(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "terminal")
	if !app.Enabled("id:set-radial-size") {
		t.Fatal("radial size is disabled for the default radial style")
	}
	choose(t, app, "set-menu-style", 0)
	app.WaitUntil(2*time.Second, func() bool { return !app.Enabled("id:set-radial-size") })
	choose(t, app, "set-menu-style", 1)
	if got := a.config().MenuStyle; got != config.MenuStyleRadial {
		t.Fatalf("style = %q", got)
	}
	app.WaitUntil(2*time.Second, func() bool { return app.Enabled("id:set-radial-size") })
	app.Clear("id:set-radial-size")
	app.Type("id:set-radial-size", "437")
	app.Submit("id:set-radial-size")
	if got := a.config().RadialSize; got != 437 {
		t.Fatalf("manual radial size = %v, want 437", got)
	}
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MenuStyle != "radial" || loaded.RadialSize != 437 {
		t.Fatalf("saved menu settings = %+v", loaded)
	}
	choose(t, app, "set-menu-style", 0)
	app.WaitUntil(2*time.Second, func() bool { return !app.Enabled("id:set-radial-size") })
	if a.config().RadialSize != 437 {
		t.Fatal("switching presentation erased the size")
	}
}

func TestMenuSettingsRadialPaddingPersistence(t *testing.T) {
	a, app, path := settingsControlApp(t)
	page(app, "terminal")
	if !app.Enabled("id:set-radial-padding") {
		t.Fatal("radial padding is disabled for the default radial style")
	}
	choose(t, app, "set-menu-style", 0)
	app.WaitUntil(2*time.Second, func() bool { return !app.Enabled("id:set-radial-padding") })
	choose(t, app, "set-menu-style", 1)
	app.WaitUntil(2*time.Second, func() bool { return app.Enabled("id:set-radial-padding") })
	app.Clear("id:set-radial-padding")
	app.Type("id:set-radial-padding", "0")
	app.Submit("id:set-radial-padding")
	if got := a.config().RadialPadding; got != 0 {
		t.Fatalf("radial padding = %v, want explicit zero", got)
	}
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RadialPadding != 0 {
		t.Fatalf("saved radial padding = %v, want zero", loaded.RadialPadding)
	}
	choose(t, app, "set-menu-style", 0)
	app.WaitUntil(2*time.Second, func() bool { return !app.Enabled("id:set-radial-padding") })
	if a.config().RadialPadding != 0 {
		t.Fatal("switching presentation erased the padding")
	}
}

func TestMenuSettingsHideShowReorderAndRestore(t *testing.T) {
	a, app, path := settingsControlApp(t)
	a.updateConfig(func(c *config.Config) { c.MenuItems = config.AllMenuItems() })
	app.Settle()
	page(app, "terminal")
	choose(t, app, "set-menu-style", 1)
	app.Clear("id:set-radial-size")
	app.Type("id:set-radial-size", "440")
	app.Submit("id:set-radial-size")
	app.Clear("id:set-radial-padding")
	app.Type("id:set-radial-padding", "19")
	app.Submit("id:set-radial-padding")

	app.Press("id:menu-item-copy")
	app.WaitUntil(2*time.Second, func() bool { return !menuIDVisible(a.config().MenuItems, "copy") })
	if !app.Exists("id:menu-item-copy") {
		t.Fatal("hiding copy removed its editor row")
	}
	if app.Enabled("id:menu-up-copy") || app.Enabled("id:menu-down-copy") {
		t.Fatal("hidden item has non-persistent move controls")
	}
	app.Press("id:menu-item-copy")
	app.WaitUntil(2*time.Second, func() bool { return menuIDVisible(a.config().MenuItems, "copy") })

	if app.Enabled("id:menu-up-new-tab") {
		t.Fatal("first visible item can move up")
	}
	app.Press("id:menu-down-new-tab")
	app.WaitUntil(2*time.Second, func() bool {
		return reflect.DeepEqual(a.config().MenuItems[:2], []string{"close-tab", "new-tab"})
	})
	app.Press("id:menu-up-new-tab")
	app.WaitUntil(2*time.Second, func() bool {
		return reflect.DeepEqual(a.config().MenuItems[:2], []string{"new-tab", "close-tab"})
	})
	last := a.config().MenuItems[len(a.config().MenuItems)-1]
	if app.Enabled("id:menu-down-" + last) {
		t.Fatalf("last visible item %s can move down", last)
	}

	for _, id := range config.AllMenuItems() {
		if id != "settings" {
			app.Press("id:menu-item-" + id)
		}
	}
	app.Settle()
	if got := a.config().MenuItems; !reflect.DeepEqual(got, []string{"settings"}) {
		t.Fatalf("visible items = %v", got)
	}
	if app.Enabled("id:menu-item-settings") {
		t.Fatal("the last visible checkbox is not protected")
	}
	app.Press("id:menu-reset")
	app.Settle()
	if !reflect.DeepEqual(a.config().MenuItems, config.DefaultMenuItems()) {
		t.Fatalf("reset items = %v", a.config().MenuItems)
	}
	if a.config().MenuStyle != "radial" || a.config().RadialSize != 440 || a.config().RadialPadding != 19 || a.config().RightClick != "menu" {
		t.Fatal("reset changed style, size, padding or right-click behavior")
	}
	loaded, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.MenuItems, config.DefaultMenuItems()) || loaded.RadialSize != 440 || loaded.RadialPadding != 19 {
		t.Fatalf("saved reset = %+v", loaded)
	}
}

func TestMenuEditorOrderKeepsHiddenRowsDeterministic(t *testing.T) {
	cfg := config.Default()
	cfg.MenuItems = []string{"settings", "copy"}
	got := menuEditorOrder(cfg)
	want := []string{"settings", "copy", "new-tab", "close-tab", "paste", "select-all", "clear", "zoom-in", "zoom-out", "zoom-reset"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("editor order = %v, want %v", got, want)
	}
}

func TestMenuSettingsSearchKeywords(t *testing.T) {
	_, app, _ := settingsControlApp(t)
	app.Type("id:settings-search", "radial")
	app.Find("id:settings-terminal-menu-style")
	app.Find("id:settings-terminal-radial-size")
	app.Find("id:settings-terminal-radial-padding")
}
