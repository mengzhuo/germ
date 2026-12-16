package terminal

import (
	"testing"
	"time"
)

// A key bound after an input method commits must still reach the program.
// Windows once left the view believing a composition was active after
// switching the input method, which hid every Control key binding.
func TestGermControlKeyAfterComposition(t *testing.T) {
	app, term, conn, _ := behaviorMouseApp(t, func(v *View) {
		v.AutoFocus = true
		v.Label = "Terminal"
	})
	app.WaitUntil(5*time.Second, func() bool { return len(app.Query("label:Terminal")) == 1 })
	app.Settle()
	app.Compose("label:Terminal", "ni")
	app.Commit("label:Terminal", "你")
	app.Settle()
	app.Key("mod+b")
	behaviorMouseInput(t, app, term, conn, "你\x02")
}
