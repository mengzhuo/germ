package terminal

// A minimal clipboard bridge for the Gio host: program clipboard writes are
// declined here; Germ's Gio layer owns copy/paste through its own commands.

import "github.com/mengzhuo/germ/internal/terminal/internal/vt"

type clipboardHost struct{}

func (h *clipboardHost) revoke() {}

func (t *Terminal) requestClipboard(req vt.ClipboardRead) (vt.ClipboardReply, vt.ClipboardAnswer) {
	return vt.ClipboardReply{}, vt.ClipboardRefused
}

func (t *Terminal) writeClipboard(text string, primary bool) bool {
	if t.opts.OnClipboardWrite == nil || !t.opts.OnClipboardWrite(text, primary) {
		return false
	}
	// Mirror terminals expect program clipboard writes on their own queue; the
	// terminal mutex is already held while govt invokes this effect.
	for _, m := range t.mirrors {
		m.clipOut = queueClip(m.clipOut, text)
	}
	return true
}
