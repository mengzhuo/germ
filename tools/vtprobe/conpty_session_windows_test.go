//go:build windows

package vtprobe

import (
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/conpty"
	"golang.org/x/sys/windows"
)

type ptyTransport struct {
	pty       *conpty.ConPty
	replies   *Capture
	raw       *Capture
	closeOnce sync.Once
}

func (p *ptyTransport) Read(buf []byte) (int, error) {
	n, err := p.pty.Read(buf)
	if n > 0 {
		_, _ = p.raw.Write(buf[:n])
	}
	return n, err
}

func (p *ptyTransport) Write(buf []byte) (int, error) {
	_, _ = p.replies.Write(buf)
	return p.pty.Write(buf)
}

func (p *ptyTransport) Resize(cols, rows int) error { return p.pty.Resize(cols, rows) }

func (p *ptyTransport) Close() error {
	p.closeOnce.Do(func() {
		_ = p.replies.Close()
		_ = p.raw.Close()
		_ = p.pty.Close()
	})
	return nil
}

type ptySession struct {
	pty       *conpty.ConPty
	transport *ptyTransport
	engine    Engine
	raw       *Capture
	replies   *Capture
	process   windows.Handle
	closeOnce sync.Once
}

func startPTYSession(t *testing.T, engineName, path string, args []string, extraEnv []string) *ptySession {
	t.Helper()
	pty, err := conpty.New(80, 24, 0)
	if err != nil {
		t.Fatalf("FAIL create ConPTY: %v", err)
	}
	pid, handle, err := pty.Spawn(path, args, &syscall.ProcAttr{Env: append(os.Environ(), extraEnv...)})
	if err != nil {
		_ = pty.Close()
		t.Fatalf("FAIL spawn %s: %v", path, err)
	}
	if pid < 1 {
		_ = windows.TerminateProcess(windows.Handle(handle), 1)
		_ = windows.CloseHandle(windows.Handle(handle))
		_ = pty.Close()
		t.Fatal("FAIL invalid child PID")
	}
	transport := &ptyTransport{pty: pty, replies: newCapture(1 << 20), raw: newCapture(4 << 20)}
	engine, err := newEngine(engineName, transport)
	if err != nil {
		_ = windows.TerminateProcess(windows.Handle(handle), 1)
		_ = windows.CloseHandle(windows.Handle(handle))
		_ = transport.Close()
		t.Fatalf("FAIL engine on ConPTY: %v", err)
	}
	session := &ptySession{
		pty:       pty,
		transport: transport,
		engine:    engine,
		raw:       transport.raw,
		replies:   transport.replies,
		process:   windows.Handle(handle),
	}
	t.Cleanup(session.close)
	return session
}

func (s *ptySession) close() {
	s.closeOnce.Do(func() {
		_ = s.engine.Close()
		_ = s.transport.Close()
		if status, _ := windows.WaitForSingleObject(s.process, 0); status != uint32(windows.WAIT_OBJECT_0) {
			_ = windows.TerminateProcess(s.process, 1)
			_, _ = windows.WaitForSingleObject(s.process, 3000)
		}
		_ = windows.CloseHandle(s.process)
	})
}

func (s *ptySession) command(t *testing.T, command string) {
	t.Helper()
	if _, err := s.pty.Write([]byte(command + "\r")); err != nil {
		t.Fatal(err)
	}
}

func startHelperSession(t *testing.T, engineName string) *ptySession {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	session := startPTYSession(t, engineName, executable, []string{executable}, []string{"GERM_VTPROBE_HELPER=1"})
	if _, err := session.raw.Take([]byte("READY 80 24"), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	return session
}

func (s *ptySession) result(t *testing.T, id string) (byte, []byte) {
	t.Helper()
	before, err := s.raw.Take([]byte("RESULT "+id+" "), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	header, err := s.raw.TakeN(6, 5*time.Second)
	if err != nil || header[1] != ' ' {
		t.Fatalf("FAIL result header=%q err=%v wire=%q", header, err, before)
	}
	length, err := strconv.ParseUint(string(header[2:]), 16, 16)
	if err != nil {
		t.Fatalf("FAIL result length=%q: %v", header, err)
	}
	encoded, err := s.raw.TakeN(int(length)*2, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := hex.DecodeString(string(encoded))
	if err != nil {
		t.Fatalf("FAIL result payload=%q: %v", encoded, err)
	}
	t.Logf("ConPTY helper id=%s status=%c payload=%x wire=%q", id, header[0], payload, before)
	if header[0] == 'E' {
		t.Fatalf("FAIL helper error=%q", payload)
	}
	return header[0], payload
}

func (s *ptySession) query(t *testing.T, id string, query []byte) (reply, engineReply []byte) {
	t.Helper()
	s.command(t, "QUERY "+id+" "+hex.EncodeToString(query))
	status, payload := s.result(t, id)
	if status == 'R' {
		reply = payload
	} else if status != 'N' {
		t.Fatalf("FAIL query status=%c payload=%q", status, payload)
	}
	marker := "ECHO " + id + "barrier"
	if err := s.engine.Send([]byte(marker + "\r")); err != nil {
		t.Fatal(err)
	}
	before, err := s.replies.Take([]byte(marker+"\r"), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	engineReply = before
	if _, err := s.raw.Take([]byte("BARRIER "+id+"barrier"), 3*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = waitScreen(t, s.engine, "BARRIER "+id+"barrier")
	if strings.Contains(normalizeText(s.engine.Text()), "libghostty") {
		t.Errorf("DIFF query reply leaked to screen: %q", normalizeText(s.engine.Text()))
	}
	return reply, engineReply
}

func (s *ptySession) exit(t *testing.T) {
	t.Helper()
	s.command(t, "EXIT")
	waitProcess(t, s)
}

func waitPTYSize(t *testing.T, session *ptySession, wantCols, wantRows int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		cols, rows, err := session.pty.Size()
		if err == nil && cols == wantCols && rows == wantRows {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("FAIL PTY size=%dx%d want=%dx%d err=%v", cols, rows, wantCols, wantRows, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitProcess(t *testing.T, session *ptySession) {
	t.Helper()
	status, err := windows.WaitForSingleObject(session.process, 5000)
	if err != nil || status != uint32(windows.WAIT_OBJECT_0) {
		t.Fatalf("process wait status=%d err=%v", status, err)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(session.process, &exitCode); err != nil {
		t.Fatal(err)
	}
	if exitCode != 0 {
		t.Fatalf("process exit code = %d", exitCode)
	}
}

func waitScreen(t *testing.T, engine Engine, want string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		text := normalizeText(engine.Text())
		if strings.Contains(text, want) {
			return text
		}
		if time.Now().After(deadline) {
			t.Fatalf("screen did not receive %q; last=%q", want, text)
		}
		// Poll asynchronous screen consumption, not reply presence.
		time.Sleep(10 * time.Millisecond)
	}
}
