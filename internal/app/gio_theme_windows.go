//go:build windows

package app

import (
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"
)

var gioSystemTheme struct {
	mu    sync.Mutex
	at    time.Time
	light bool
}

// gioSystemLight follows Windows' app appearance. The registry is read at
// most every two seconds; the value only changes when the user changes it.
func gioSystemLight() bool {
	g := &gioSystemTheme
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Since(g.at) < 2*time.Second {
		return g.light
	}
	g.at = time.Now()
	g.light = false
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return g.light
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err == nil {
		g.light = v != 0
	}
	return g.light
}
