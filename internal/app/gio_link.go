package app

// Opening an About link must not block the UI thread; the browser is started
// and the process detached from the window loop.

import (
	"os/exec"
	"runtime"
)

func gioOpenURL(href string) {
	if href == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", href)
	case "darwin":
		cmd = exec.Command("open", href)
	default:
		cmd = exec.Command("xdg-open", href)
	}
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { _ = cmd.Wait() }()
}
