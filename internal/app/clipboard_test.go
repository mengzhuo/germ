package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal"

	"github.com/mengzhuo/germ/internal/config"
)

// TestTerminalClipboardWriteOption checks the setting reaches the view, and
// that the Git Bash paste keys are bound beside the Ctrl+Shift ones.
func TestTerminalClipboardWriteOption(t *testing.T) {
	a := New(Options{Config: config.Default()})
	a.cfg.RightClick = "ignore" // the raw view, not Germ's menu wrapper
	tb := &tab{ref: &terminal.Ref{}}
	view, ok := a.terminalView(tb, nil).(terminal.View)
	if !ok {
		t.Fatal("terminalView did not build a terminal.View")
	}
	if !view.AllowClipboardWrite {
		t.Error("the default settings do not let programs write the clipboard")
	}
	pastes := false
	for _, bind := range view.Keybinds {
		if bind.Key == "shift+insert" && bind.Action == terminal.PasteFromClipboard {
			pastes = true
		}
	}
	if !pastes {
		t.Errorf("shift+insert does not paste: %+v", view.Keybinds)
	}

	a.updateConfig(func(c *config.Config) { c.ClipboardWrite = false })
	view, ok = a.terminalView(tb, nil).(terminal.View)
	if !ok || view.AllowClipboardWrite {
		t.Error("turning the setting off left programs able to write the clipboard")
	}
}
