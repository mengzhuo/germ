//go:build !windows

package shell

import "os/exec"

// hideWindow does nothing where console programs have no window to flash.
func hideWindow(cmd *exec.Cmd) {}
