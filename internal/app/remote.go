// Remote control: everything the window can do, as plain methods another
// goroutine can call. The MCP server in internal/mcp is a thin protocol
// layer over these; they are also the natural place for a future CLI or
// test to drive the app.
package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/base/terminal"

	"github.com/mengzhuo/germ/internal/config"
)

// SessionInfo describes a session to a controller.
type SessionInfo struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	Dir    string `json:"dir"`
	Exited bool   `json:"exited"`
	Active bool   `json:"active"`
}

// Sessions lists the sessions, the active one marked.
func (a *App) Sessions() []SessionInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]SessionInfo, len(a.tabs))
	for i, tb := range a.tabs {
		out[i] = SessionInfo{
			Index:  i,
			Title:  tb.term.Title(),
			Dir:    tb.term.Dir(),
			Exited: tb.exited,
			Active: i == a.active,
		}
	}
	return out
}

// tabAt returns the session at index, or an error a controller can show.
func (a *App) tabAt(index int) (*tab, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if index < 0 || index >= len(a.tabs) {
		return nil, fmt.Errorf("no session %d", index)
	}
	return a.tabs[index], nil
}

// CloseSession ends the session at index, as closing its tab would.
func (a *App) CloseSession(index int) error {
	return a.closeAt(index)
}

// SendText types text into the session at index, as the keyboard would.
func (a *App) SendText(index int, text string) error {
	tb, err := a.tabAt(index)
	if err != nil {
		return err
	}
	a.mu.Lock()
	exited := tb.exited
	a.mu.Unlock()
	if exited {
		return fmt.Errorf("session %d has exited", index)
	}
	tb.term.Send([]byte(text))
	return nil
}

// SessionText is the session's screen and scrollback as text.
func (a *App) SessionText(index int) (string, error) {
	tb, err := a.tabAt(index)
	if err != nil {
		return "", err
	}
	return tb.term.Text(), nil
}

// ZoomSession changes the session's text size: "in", "out" or "reset".
// It reports whether a live view took the change; a session whose tab has
// never been shown has none.
func (a *App) ZoomSession(index int, action string) (bool, error) {
	tb, err := a.tabAt(index)
	if err != nil {
		return false, err
	}
	var act terminal.Action
	switch action {
	case "in":
		act = terminal.IncreaseFontSize
	case "out":
		act = terminal.DecreaseFontSize
	case "reset":
		act = terminal.ResetFontSize
	default:
		return false, fmt.Errorf("zoom action must be in, out or reset, not %q", action)
	}
	return tb.ref.Perform(act, 1), nil
}

// ConfigJSON is the settings in effect, as JSON.
func (a *App) ConfigJSON() ([]byte, error) {
	return json.MarshalIndent(a.config(), "", "  ")
}

// ApplyConfigPatch merges a JSON object into the settings: the fields it
// names change, the rest stay. It answers the settings in effect after,
// which is what the file holds too.
func (a *App) ApplyConfigPatch(patch []byte) ([]byte, error) {
	if len(patch) == 0 {
		return nil, fmt.Errorf("empty settings patch")
	}
	cfg := a.config()
	// Unmarshal reuses a JSON array's backing storage; keep the live palette
	// unchanged until updateConfig can compare and apply the complete patch.
	cfg.Theme.Palette = slices.Clone(cfg.Theme.Palette)
	if err := json.Unmarshal(patch, &cfg); err != nil {
		return nil, fmt.Errorf("settings patch: %w", err)
	}
	a.updateConfig(func(c *config.Config) { *c = cfg })
	return a.ConfigJSON()
}
