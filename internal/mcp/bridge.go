package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"
)

// Bridge connects an MCP client's stdio to the running window's socket:
// the client speaks the standard stdio transport, the window hears the
// same newline-delimited JSON-RPC. Bridge does no parsing beyond the
// endpoint file and the token line.
func Bridge(ep Endpoint, stdin io.Reader, stdout io.Writer) error {
	conn, err := net.DialTimeout("tcp", ep.Address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("mcp: cannot reach the Germ window at %s: %w", ep.Address, err)
	}
	defer conn.Close()

	auth, err := json.Marshal(map[string]string{"token": ep.Token})
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	if _, err := conn.Write(append(auth, '\n')); err != nil {
		return fmt.Errorf("mcp: %w", err)
	}

	// The window closes the connection as it exits; that ends the copy
	// from it, and the bridge with it.
	go func() {
		io.Copy(conn, stdin)
		if cw, ok := conn.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		}
	}()
	if _, err := io.Copy(stdout, conn); err != nil {
		return fmt.Errorf("mcp: the window's connection ended: %w", err)
	}
	return nil
}
