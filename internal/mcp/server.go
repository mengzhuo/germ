// Package mcp exposes a running Germ window to external controllers over
// the Model Context Protocol.
//
// The window listens on the loopback interface with a per-run token, and
// writes both to an endpoint file beside the settings. `germ -mcp` reads
// that file and bridges an MCP client's stdio to the socket, so any MCP
// client can drive the window with the standard stdio transport.
package mcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/mengzhuo/germ/internal/terminal"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mengzhuo/germ/internal/app"
	"github.com/mengzhuo/germ/internal/shell"
)

// Endpoint is what a controller needs to reach the window: the loopback
// address and this run's token.
type Endpoint struct {
	Address string `json:"address"`
	Token   string `json:"token"`
}

// ReadEndpoint reads the endpoint file the window wrote.
func ReadEndpoint(path string) (Endpoint, error) {
	var ep Endpoint
	data, err := os.ReadFile(path)
	if err != nil {
		return ep, fmt.Errorf("mcp: no endpoint file at %s: is a Germ window running? %w", path, err)
	}
	if err := json.Unmarshal(data, &ep); err != nil {
		return ep, fmt.Errorf("mcp: endpoint file %s: %w", path, err)
	}
	if ep.Address == "" || ep.Token == "" {
		return ep, fmt.Errorf("mcp: endpoint file %s is incomplete", path)
	}
	return ep, nil
}

// Server is the window's MCP endpoint: one listener, a session per
// connection.
type Server struct {
	app     *app.App
	srv     *sdk.Server
	ln      net.Listener
	token   string
	address string
	addr    string

	mu     sync.Mutex
	conns  map[net.Conn]bool
	closed bool
}

// Options configure a Server: the app's version, the address it listens on
// and the token a client presents.
type Options struct {
	Version string
	Address string
	Token   string
}

// New makes a Server exposing everything the window does.
func New(a *app.App, opts Options) *Server {
	s := &Server{app: a, token: opts.Token, addr: opts.Address}
	s.srv = sdk.NewServer(&sdk.Implementation{Name: "germ", Version: opts.Version}, nil)
	s.tools()
	return s
}

// Address is the loopback address the server listens on.
func (s *Server) Address() string { return s.address }

// Start listens on the loopback interface, picks a token, and writes the
// endpoint file at path. The window keeps running if this fails; the error
// says why external control is unavailable.
func (s *Server) Start(path string) error {
	if s.token == "" {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return fmt.Errorf("mcp: token: %w", err)
		}
		s.token = hex.EncodeToString(token)
	}

	addr := s.addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("mcp: listen: %w", err)
	}
	// The external control surface is loopback-only by contract; never let a
	// config value expose it on a network interface.
	if tcp, ok := ln.Addr().(*net.TCPAddr); !ok || !tcp.IP.IsLoopback() {
		ln.Close()
		return fmt.Errorf("mcp: listen address must be loopback, got %s", ln.Addr())
	}
	s.ln = ln
	s.address = ln.Addr().String()

	data, err := json.MarshalIndent(Endpoint{Address: s.address, Token: s.token}, "", "  ")
	if err != nil {
		ln.Close()
		return fmt.Errorf("mcp: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		ln.Close()
		return fmt.Errorf("mcp: %w", err)
	}
	// Only this user should read the token.
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		ln.Close()
		return fmt.Errorf("mcp: endpoint file: %w", err)
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // Close stops the loop.
			}
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				conn.Close()
				return
			}
			if s.conns == nil {
				s.conns = map[net.Conn]bool{}
			}
			s.conns[conn] = true
			s.mu.Unlock()
			go s.serve(conn)
		}
	}()
	return nil
}

// Close stops the listener and every connection, and removes the
// endpoint file so a client does not connect to the next run by mistake.
func (s *Server) Close(endpoint string) {
	if s.ln != nil {
		s.ln.Close()
	}
	s.mu.Lock()
	s.closed = true
	for conn := range s.conns {
		conn.Close()
	}
	s.conns = nil
	s.mu.Unlock()
	if endpoint != "" {
		// Another instance may have taken over the same endpoint path. Only
		// remove the file if it still points at this server, never someone else's.
		if ep, err := ReadEndpoint(endpoint); err == nil && ep.Address == s.address && ep.Token == s.token {
			os.Remove(endpoint)
		}
	}
}

// serve authenticates a connection by its first line, then speaks MCP
// over newline-delimited JSON-RPC, the stdio framing on a socket.
func (s *Server) serve(conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		conn.Close()
	}()
	// Bound the unauthenticated read: an idle or garbage-speaking client must
	// not pin a goroutine/FD or grow memory without limit.
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(conn)
	line, err := br.ReadSlice('\n')
	if err != nil {
		return
	}
	var auth struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(line, &auth) != nil || auth.Token != s.token {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	rwc := connIO{Reader: br, conn: conn}
	s.srv.Run(context.Background(), &sdk.IOTransport{Reader: rwc, Writer: rwc})
}

// connIO is a connection with a buffered reader, after the auth line.
type connIO struct {
	*bufio.Reader
	conn net.Conn
}

func (c connIO) Write(p []byte) (int, error) { return c.conn.Write(p) }
func (c connIO) Close() error                { return c.conn.Close() }

// tools registers every window capability.
func (s *Server) tools() {
	a := s.app
	type empty struct{}
	ok := struct {
		OK bool `json:"ok"`
	}{true}

	sdk.AddTool(s.srv, &sdk.Tool{Name: "sessions_list", Description: "List the window's sessions: index, title, directory, exited and active."},
		func(context.Context, *sdk.CallToolRequest, empty) (*sdk.CallToolResult, any, error) {
			return nil, struct {
				Sessions []app.SessionInfo `json:"sessions"`
			}{a.Sessions()}, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "session_new", Description: "Open a new session in its own tab and answer its index."},
		func(context.Context, *sdk.CallToolRequest, empty) (*sdk.CallToolResult, any, error) {
			index, err := a.OpenSession()
			if err != nil {
				return nil, nil, fmt.Errorf("the session could not start: %w", err)
			}
			if index < 0 {
				return nil, nil, fmt.Errorf("the session could not start")
			}
			return nil, struct {
				Index int `json:"index"`
			}{index}, nil
		})

	type index struct {
		Index int `json:"index" jsonschema:"the session's index from sessions_list"`
	}
	sdk.AddTool(s.srv, &sdk.Tool{Name: "session_close", Description: "Close a session, ending its program."},
		func(_ context.Context, _ *sdk.CallToolRequest, in index) (*sdk.CallToolResult, any, error) {
			return nil, ok, a.CloseSession(in.Index)
		})
	sdk.AddTool(s.srv, &sdk.Tool{Name: "session_activate", Description: "Bring a session's tab to the front."},
		func(_ context.Context, _ *sdk.CallToolRequest, in index) (*sdk.CallToolResult, any, error) {
			if err := a.ValidateSession(in.Index); err != nil {
				return nil, nil, err
			}
			a.Activate(in.Index)
			return nil, ok, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "session_send", Description: "Type text into a session, as the keyboard would. Set enter to press Return afterwards."},
		func(_ context.Context, _ *sdk.CallToolRequest, in struct {
			Index int    `json:"index"`
			Text  string `json:"text"`
			Enter bool   `json:"enter,omitempty"`
		}) (*sdk.CallToolResult, any, error) {
			text := in.Text
			if in.Enter {
				text += "\r"
			}
			return nil, ok, a.SendText(in.Index, text)
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "session_read", Description: "Read a session's screen and scrollback as text."},
		func(_ context.Context, _ *sdk.CallToolRequest, in index) (*sdk.CallToolResult, any, error) {
			text, err := a.SessionText(in.Index)
			if err != nil {
				return nil, nil, err
			}
			return nil, struct {
				Text string `json:"text"`
			}{text}, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "session_zoom", Description: "Change a session's text size: in, out or reset. Answers whether a live view applied it."},
		func(_ context.Context, _ *sdk.CallToolRequest, in struct {
			Index  int    `json:"index"`
			Action string `json:"action" jsonschema:"in, out or reset"`
		}) (*sdk.CallToolResult, any, error) {
			applied, err := a.ZoomSession(in.Index, in.Action)
			if err != nil {
				return nil, nil, err
			}
			return nil, struct {
				Applied bool `json:"applied"`
			}{applied}, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "settings_get", Description: "Read the settings in effect as a JSON object."},
		func(context.Context, *sdk.CallToolRequest, empty) (*sdk.CallToolResult, any, error) {
			data, err := a.ConfigJSON()
			if err != nil {
				return nil, nil, err
			}
			return nil, struct {
				Settings json.RawMessage `json:"settings"`
			}{data}, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "settings_set", Description: "Change settings with a partial JSON object: the named fields change, the rest stay. Changes save and apply as the settings panel's do. Answers the settings in effect."},
		func(_ context.Context, _ *sdk.CallToolRequest, in struct {
			Patch map[string]any `json:"patch" jsonschema:"a partial settings object, such as {\"font\":{\"size\":16}}"`
		}) (*sdk.CallToolResult, any, error) {
			if in.Patch == nil {
				return nil, nil, fmt.Errorf("settings patch must be an object")
			}
			patch, err := json.Marshal(in.Patch)
			if err != nil {
				return nil, nil, fmt.Errorf("settings patch: %w", err)
			}
			data, err := a.ApplyConfigPatch(patch)
			if err != nil {
				return nil, nil, err
			}
			return nil, struct {
				Settings json.RawMessage `json:"settings"`
			}{data}, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "settings_open", Description: "Open the window's settings panel."},
		func(context.Context, *sdk.CallToolRequest, empty) (*sdk.CallToolResult, any, error) {
			a.OpenSettings()
			return nil, ok, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "shells_list", Description: "List the shells discovered on this machine, best first."},
		func(context.Context, *sdk.CallToolRequest, empty) (*sdk.CallToolResult, any, error) {
			found := shell.Lookup()
			out := make([]shell.Shell, len(found))
			copy(out, found)
			return nil, struct {
				Shells []shell.Shell `json:"shells"`
			}{out}, nil
		})

	sdk.AddTool(s.srv, &sdk.Tool{Name: "themes_list", Description: "List the Ghostty terminal themes a session can use."},
		func(context.Context, *sdk.CallToolRequest, empty) (*sdk.CallToolResult, any, error) {
			names := terminal.GhosttyThemes()
			sort.Strings(names)
			return nil, struct {
				Themes []string `json:"themes"`
			}{names}, nil
		})
}
