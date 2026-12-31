package pty

import (
	"errors"
	"os"
	"slices"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
)

func TestWaitCloseKillAfterNaturalExit(t *testing.T) {
	cmd := os.Getenv("COMSPEC")
	if cmd == "" {
		cmd = `C:\Windows\System32\cmd.exe`
	}
	p, err := Start(Options{Path: cmd, Args: []string{cmd, "/D", "/C", "exit 0"}})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })

	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-p.Exited():
	case <-timer.C:
		_ = p.Kill()
		t.Fatal("process did not exit within 20 seconds")
	}
	code, err := p.Wait()
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if code != 0 {
		t.Fatalf("Wait exit code = %d, want 0", code)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close after Wait: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := p.Kill(); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("Kill after Wait error = %v, want os.ErrProcessDone", err)
	}
	p.mu.Lock()
	process := p.process
	p.mu.Unlock()
	if process != 0 {
		t.Fatalf("process handle = %#x after Wait, want 0", process)
	}
}

func TestWaitErrorClearsProcess(t *testing.T) {
	// A non-multiple-of-four handle cannot name a valid Windows kernel object.
	p := &PTY{sys: sys{process: syscall.Handle(0xdeadbeef)}}
	if _, err := p.wait(); err == nil {
		t.Fatal("wait with an invalid handle returned nil error")
	}
	p.mu.Lock()
	process := p.process
	p.mu.Unlock()
	if process != 0 {
		t.Fatalf("process handle = %#x after wait error, want 0", process)
	}
}

func TestProcThreadAttributeListSize(t *testing.T) {
	tests := []struct {
		name     string
		size     uintptr
		queryErr error
		want     uintptr
		wantErr  bool
	}{
		{name: "normal insufficient buffer", size: 128, queryErr: syscall.ERROR_INSUFFICIENT_BUFFER, want: 128},
		{name: "zero size", queryErr: syscall.ERROR_INSUFFICIENT_BUFFER, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			got, err := procThreadAttributeListSize(func(size *uintptr) error {
				called = true
				*size = tt.size
				return tt.queryErr
			})
			if !called {
				t.Fatal("size query was not called")
			}
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("size = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestEnvironmentBlock(t *testing.T) {
	env := []string{"beta=2", "Alpha=first", "=C:=C:\\work", "alpha=second", "aardvark=0"}
	original := slices.Clone(env)
	block, err := environmentBlock(env)
	if err != nil {
		t.Fatalf("environmentBlock: %v", err)
	}
	want := utf16.Encode([]rune("=C:=C:\\work\x00aardvark=0\x00Alpha=first\x00alpha=second\x00beta=2\x00\x00"))
	if !slices.Equal(block, want) {
		t.Fatalf("environment block = %q, want %q", utf16.Decode(block), utf16.Decode(want))
	}
	if !slices.Equal(env, original) {
		t.Fatalf("environmentBlock mutated input: got %q, want %q", env, original)
	}
}

func TestEnvironmentBlockRejectsNUL(t *testing.T) {
	if _, err := environmentBlock([]string{"GOOD=1", "BAD=before\x00after"}); err == nil {
		t.Fatal("environmentBlock accepted an entry containing NUL")
	}
}

func TestEnvironmentBlockEmpty(t *testing.T) {
	block, err := environmentBlock(nil)
	if err != nil {
		t.Fatalf("environmentBlock(nil): %v", err)
	}
	if want := []uint16{0, 0}; !slices.Equal(block, want) {
		t.Fatalf("environmentBlock(nil) = %v, want %v", block, want)
	}
}
