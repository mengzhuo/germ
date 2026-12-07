package terminal

import (
	"encoding/base64"
	"testing"
	"time"
)

// OSC 52 is how tmux, vim and remote programs copy: the terminal must take it
// only when the app allows it, which is what makes a paste afterwards work.
func TestGermOsc52WriteNeedsPermission(t *testing.T) {
	for _, allow := range []bool{false, true} {
		app, term, _, _ := behaviorMouseApp(t, func(v *View) { v.AllowClipboardWrite = allow })
		app.Clipboard = ""
		payload := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("from-tmux")) + "\x07"
		term.Feed([]byte(payload))
		want := ""
		if allow {
			want = "from-tmux"
		}
		app.WaitUntil(2*time.Second, func() bool { return app.Clipboard == want })
		if got := app.Clipboard; got != want {
			t.Errorf("allowed=%v: clipboard = %q, want %q", allow, got, want)
		}
	}
}
