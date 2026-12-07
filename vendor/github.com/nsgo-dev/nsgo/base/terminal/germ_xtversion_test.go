package terminal

import (
	"strings"
	"testing"
	"time"

	"github.com/mengzhuo/govt"
)

// XTVERSION is a query, not text for the screen. Its complete DCS response
// must reach the program so that full-screen applications can consume it
// without displaying the emulator identification.
func TestGermXtversionRepliesWithoutDrawing(t *testing.T) {
	conn := newBehaviorConn()
	term, err := New(Options{Conn: conn})
	if err != nil {
		t.Skip(err)
	}
	defer term.Close()
	// The reply is the library's own version, so the test follows it
	// rather than pinning a number a module bump would invalidate.
	want := "\x1bP>|govt " + govt.Version + "\x1b\\"
	awaitReply := func() string {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		var reply string
		for time.Now().Before(deadline) {
			reply += conn.take()
			if reply == want {
				return reply
			}
			time.Sleep(time.Millisecond)
		}
		return reply
	}
	for _, query := range []string{"\x1b[>q", "\x1b[>0q"} {
		term.Feed([]byte(query))
		if got := awaitReply(); got != want {
			t.Errorf("XTVERSION reply to %q = %q, want %q", query, got, want)
		}
	}
	term.Feed([]byte("before\x1b[>qafter"))
	if got := awaitReply(); got != want {
		t.Errorf("XTVERSION reply = %q, want %q", got, want)
	}
	if got := term.Text(); strings.Contains(got, "govt") || got != "beforeafter" {
		t.Errorf("screen after XTVERSION = %q, want %q", got, "beforeafter")
	}
}

// A reply the shell cannot parse is worse than no reply: with the answer off,
// the query leaves no response for the program and no text on the screen.
func TestGermXtversionReplyCanBeSilenced(t *testing.T) {
	SetXTVERSIONReply(false)
	t.Cleanup(func() { SetXTVERSIONReply(true) })

	conn := newBehaviorConn()
	term, err := New(Options{Conn: conn})
	if err != nil {
		t.Skip(err)
	}
	defer term.Close()
	term.Feed([]byte("\x1b[>q"))
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		if reply := conn.take(); reply != "" {
			t.Fatalf("reply = %q, want none", reply)
		}
		time.Sleep(time.Millisecond)
	}
	if got := term.Text(); strings.Contains(got, "govt") {
		t.Fatalf("screen = %q, want no emulator name", got)
	}
}
