package terminal

// A minimal clipboard bridge for the Gio host: program clipboard writes are
// declined here; Germ's Gio layer owns copy/paste through its own commands.

import "github.com/mengzhuo/germ/internal/terminal/internal/vt"

type clipboardHost struct{}

func (h *clipboardHost) revoke() {}

func (t *Terminal) requestClipboard(req vt.ClipboardRead) (vt.ClipboardReply, vt.ClipboardAnswer) {
	return vt.ClipboardReply{}, vt.ClipboardRefused
}

func (t *Terminal) writeClipboard(text string, primary bool) bool { return false }
