package mcp

import (
	"path/filepath"
	"testing"

	"github.com/mengzhuo/germ/internal/app"
	"github.com/mengzhuo/germ/internal/config"
)

// TestServerUsesTheConfiguredToken checks the token from the settings is the
// one the endpoint file carries and clients must present.
func TestServerUsesTheConfiguredToken(t *testing.T) {
	dir := t.TempDir()
	a := app.New(app.Options{Config: config.Default(), ConfigPath: filepath.Join(dir, "config.json")})
	t.Cleanup(a.Close)
	srv := New(a, Options{Version: "test", Address: "127.0.0.1:0", Token: "0123456789abcdef0123456789abcdef"})
	endpoint := filepath.Join(dir, "mcp.json")
	if err := srv.Start(endpoint); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close(endpoint) })
	ep, err := ReadEndpoint(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Token != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("endpoint token = %q, want the configured one", ep.Token)
	}
}
