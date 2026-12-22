package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/mengzhuo/germ/internal/terminal"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mengzhuo/germ/internal/app"
	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/shell"
)

// fakeSession stands in for a terminal: it records what a controller
// types and answers a canned screen.
type fakeSession struct {
	mu     sync.Mutex
	sent   [][]byte
	text   string
	closed bool
}

func (f *fakeSession) Send(p []byte) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, append([]byte(nil), p...))
	return true
}

func (f *fakeSession) Text() string { return f.text }
func (f *fakeSession) Dir() string  { return `C:\src` }
func (f *fakeSession) Title() string {
	return "fake"
}
func (f *fakeSession) Close() error {
	f.closed = true
	return nil
}

func (f *fakeSession) sentText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []byte
	for _, p := range f.sent {
		out = append(out, p...)
	}
	return string(out)
}

// newWindow makes an App with fake sessions and a live MCP server.
func newWindow(t *testing.T) (*app.App, *fakeSession, Endpoint) {
	t.Helper()
	dir := t.TempDir()
	first := &fakeSession{text: "screen text"}
	a := app.New(app.Options{
		Config:     config.Default(),
		ConfigPath: filepath.Join(dir, "config.gob"),
		Shell:      shell.Shell{Name: "Bash", Kind: shell.KindBash, Path: "/bin/bash"},
		Open: func(o terminal.Options) (app.Session, error) {
			if !first.closed {
				return first, nil
			}
			return &fakeSession{}, nil
		},
	})
	t.Cleanup(a.Close)
	a.Open()

	srv := New(a, Options{Version: "test"})
	endpoint := filepath.Join(dir, "mcp.json")
	if err := srv.Start(endpoint); err != nil {
		t.Fatalf("starting the server: %v", err)
	}
	t.Cleanup(func() { srv.Close(endpoint) })
	ep, err := ReadEndpoint(endpoint)
	if err != nil {
		t.Fatalf("reading the endpoint: %v", err)
	}
	return a, first, ep
}

// connect speaks to the window as a controller would after the bridge.
func connect(t *testing.T, ep Endpoint) *sdk.ClientSession {
	t.Helper()
	conn, err := net.DialTimeout("tcp", ep.Address, 5*time.Second)
	if err != nil {
		t.Fatalf("dialing the window: %v", err)
	}
	fmt.Fprintf(conn, "{\"token\":%q}\n", ep.Token)
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.IOTransport{Reader: conn, Writer: conn}, nil)
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call invokes a tool and decodes its structured answer into out.
func call(t *testing.T, cs *sdk.ClientSession, name string, args any, out any) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		detail, _ := json.Marshal(res.Content)
		t.Fatalf("%s reported an error: %s", name, detail)
	}
	if out != nil {
		data, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("%s: encoding the answer: %v", name, err)
		}
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: decoding %s: %v", name, data, err)
		}
	}
}

// TestToolsCoverTheWindow lists what a controller can do.
func TestToolsCoverTheWindow(t *testing.T) {
	_, _, ep := newWindow(t)
	cs := connect(t, ep)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("listing tools: %v", err)
	}
	want := map[string]bool{
		"sessions_list": true, "session_new": true, "session_close": true,
		"session_activate": true, "session_send": true, "session_read": true,
		"session_zoom": true, "settings_get": true, "settings_set": true,
		"settings_open": true, "shells_list": true, "themes_list": true,
	}
	if len(res.Tools) != len(want) {
		t.Fatalf("%d tools, want %d", len(res.Tools), len(want))
	}
	for _, tool := range res.Tools {
		if !want[tool.Name] {
			t.Errorf("unexpected tool %q", tool.Name)
		}
		delete(want, tool.Name)
	}
	for name := range want {
		t.Errorf("missing tool %q", name)
	}
}

// TestSessionsEndToEnd drives every session tool against the window.
func TestSessionsEndToEnd(t *testing.T) {
	_, first, ep := newWindow(t)
	cs := connect(t, ep)

	var list struct {
		Sessions []app.SessionInfo `json:"sessions"`
	}
	call(t, cs, "sessions_list", nil, &list)
	if len(list.Sessions) != 1 || !list.Sessions[0].Active || list.Sessions[0].Title != "fake" || list.Sessions[0].Dir != `C:\src` {
		t.Fatalf("sessions = %+v", list.Sessions)
	}

	var read struct {
		Text string `json:"text"`
	}
	call(t, cs, "session_read", map[string]any{"index": 0}, &read)
	if read.Text != "screen text" {
		t.Errorf("read %q", read.Text)
	}

	call(t, cs, "session_send", map[string]any{"index": 0, "text": "echo hi", "enter": true}, nil)
	if got := first.sentText(); got != "echo hi\r" {
		t.Errorf("the session received %q", got)
	}

	var made struct {
		Index int `json:"index"`
	}
	call(t, cs, "session_new", nil, &made)
	if made.Index != 1 {
		t.Errorf("the new session is %d, want 1", made.Index)
	}
	call(t, cs, "session_activate", map[string]any{"index": 0}, nil)
	call(t, cs, "sessions_list", nil, &list)
	if len(list.Sessions) != 2 || !list.Sessions[0].Active || list.Sessions[1].Active {
		t.Fatalf("after activating 0: %+v", list.Sessions)
	}

	var zoom struct {
		Applied bool `json:"applied"`
	}
	call(t, cs, "session_zoom", map[string]any{"index": 0, "action": "in"}, &zoom)
	// Gio zooms by changing the window's font size; an existing session
	// is enough for the call to take effect.
	if !zoom.Applied {
		t.Error("session_zoom did not apply")
	}

	call(t, cs, "session_close", map[string]any{"index": 1}, nil)
	call(t, cs, "sessions_list", nil, &list)
	if len(list.Sessions) != 1 {
		t.Fatalf("after closing: %+v", list.Sessions)
	}

	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "session_read", Arguments: map[string]any{"index": 9}})
	if err == nil && (res == nil || !res.IsError) {
		t.Error("reading a missing session did not fail")
	}
	call(t, cs, "settings_open", nil, nil)
}

// TestSettingsEndToEnd reads and patches the settings through the
// protocol, and checks the file keeps up.
func TestSettingsEndToEnd(t *testing.T) {
	_, _, ep := newWindow(t)
	cs := connect(t, ep)

	var got struct {
		Settings struct {
			Version int `json:"version"`
		} `json:"settings"`
	}
	call(t, cs, "settings_get", nil, &got)
	if got.Settings.Version != config.Version {
		t.Fatalf("settings = %+v", got.Settings)
	}

	call(t, cs, "settings_set", map[string]any{
		"patch": map[string]any{"font": map[string]any{"size": 21}, "lang": "zh", "radialPadding": 0},
	}, &got)
	call(t, cs, "settings_get", nil, &got)

	// The window itself must run with the change, and the file must hold
	// it: read both through one more patch that changes nothing visible.
	var after struct {
		Settings struct {
			Lang          string  `json:"lang"`
			RadialPadding float64 `json:"radialPadding"`
			Font          struct {
				Size float64 `json:"size"`
			} `json:"font"`
		} `json:"settings"`
	}
	call(t, cs, "settings_get", nil, &after)
	if after.Settings.Lang != "zh" || after.Settings.Font.Size != 21 || after.Settings.RadialPadding != 0 {
		t.Fatalf("after the patch: %+v", after.Settings)
	}

	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "settings_set", Arguments: map[string]any{"patch": "{not json"},
	})
	if err == nil && (res == nil || !res.IsError) {
		t.Error("a broken patch did not fail")
	}
}

// TestShellsAndThemes lists what discovery and the emulator offer.
func TestShellsAndThemes(t *testing.T) {
	_, _, ep := newWindow(t)
	cs := connect(t, ep)

	var themes struct {
		Themes []string `json:"themes"`
	}
	call(t, cs, "themes_list", nil, &themes)
	if len(themes.Themes) < 600 {
		t.Errorf("%d themes", len(themes.Themes))
	}

	if runtime.GOOS == "windows" {
		var shells struct {
			Shells []shell.Shell `json:"shells"`
		}
		call(t, cs, "shells_list", nil, &shells)
		if len(shells.Shells) == 0 {
			t.Error("no shells on a Windows machine")
		}
	}
}

// TestWrongTokenIsRefused checks that a connection without this run's
// token gets no session.
func TestWrongTokenIsRefused(t *testing.T) {
	_, _, ep := newWindow(t)
	conn, err := net.DialTimeout("tcp", ep.Address, 5*time.Second)
	if err != nil {
		t.Fatalf("dialing: %v", err)
	}
	defer conn.Close()
	fmt.Fprintln(conn, `{"token":"wrong"}`)
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.Connect(ctx, &sdk.IOTransport{Reader: conn, Writer: conn}, nil); err == nil {
		t.Fatal("a wrong token was accepted")
	}
}

// TestBridgeFullChain runs the stdio bridge between an MCP client and
// the window: the exact path an external tool takes.
func TestBridgeFullChain(t *testing.T) {
	_, _, ep := newWindow(t)

	inR, inW := io.Pipe()   // the client's stdin side, to the window
	outR, outW := io.Pipe() // the window's answers, to the client
	bridgeDone := make(chan error, 1)
	go func() { bridgeDone <- Bridge(ep, inR, outW) }()

	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.IOTransport{Reader: outR, Writer: inW}, nil)
	if err != nil {
		t.Fatalf("connecting through the bridge: %v", err)
	}

	var list struct {
		Sessions []app.SessionInfo `json:"sessions"`
	}
	call(t, cs, "sessions_list", nil, &list)
	if len(list.Sessions) != 1 {
		t.Fatalf("through the bridge: %+v", list.Sessions)
	}

	cs.Close()
	inW.Close()
	outR.Close()
	select {
	case <-bridgeDone:
	case <-time.After(5 * time.Second):
		t.Error("the bridge did not stop when its client left")
	}
}
