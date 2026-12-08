package app

import (
	"testing"
)

// TestGlowRowIsInTheAppearancePage keeps the glow slider where the panel
// shows it, not only in the category table.
func TestGlowRowIsInTheAppearancePage(t *testing.T) {
	_, app, _ := settingsControlApp(t)
	page(app, "appearance")
	if !app.Exists("id:settings-appearance-glow") {
		t.Fatal("the appearance page has no glow row")
	}
	if !app.Exists("id:set-glow") {
		t.Error("the glow row has no slider")
	}
}
