//go:build windows

package shell

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a probe's console program from flashing a console
// window: Germ is a GUI app, and probing must be invisible.
func hideWindow(cmd *exec.Cmd) {
	// CREATE_NO_WINDOW.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}
