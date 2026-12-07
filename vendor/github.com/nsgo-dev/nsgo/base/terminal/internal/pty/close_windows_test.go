package pty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const closeHelperEnv = "NSGO_PTY_CLOSE_HELPER"

// TestCloseTerminatesProcessBeforeCallerExits covers an application that
// closes its last terminal and immediately exits. Close must reach ConPTY
// before returning; scheduling it for later would strand the shell.
func TestCloseTerminatesProcessBeforeCallerExits(t *testing.T) {
	if os.Getenv(closeHelperEnv) == "1" {
		runCloseHelper()
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestCloseTerminatesProcessBeforeCallerExits$")
	cmd.Env = append(os.Environ(), closeHelperEnv+"=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("close helper: %v\n%s", err, output)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(output)))
	if err != nil {
		t.Fatalf("close helper did not report a PID: %v\n%s", err, output)
	}
	alive, err := processAlive(pid)
	if alive {
		_ = terminateProcess(pid)
	}
	if err != nil {
		t.Fatal(err)
	}
	if alive {
		t.Fatalf("cmd.exe (PID %d) survived Close followed by caller exit", pid)
	}
}

func runCloseHelper() {
	p, err := Start(Options{Path: `C:\Windows\System32\cmd.exe`, Args: []string{"cmd.exe", "/K"}})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ready := make(chan struct{})
	var once sync.Once
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				once.Do(func() { close(ready) })
			}
			if err != nil {
				return
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		_ = p.Kill()
		fmt.Fprintln(os.Stderr, "cmd.exe drew no prompt")
		os.Exit(2)
	}
	fmt.Println(p.Pid())
	_ = p.Close()
	os.Exit(0)
}

func processAlive(pid int) (bool, error) {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, syscall.ERROR_NOT_FOUND) || errors.Is(err, syscall.Errno(87)) { // ERROR_INVALID_PARAMETER
			return false, nil
		}
		return false, fmt.Errorf("open cmd.exe (PID %d): %w", pid, err)
	}
	defer syscall.CloseHandle(h)
	// Process teardown may finish just after Close returns; an orphaned
	// shell instead remains alive indefinitely.
	result, err := syscall.WaitForSingleObject(h, 2000)
	if err != nil {
		return false, fmt.Errorf("wait for cmd.exe (PID %d): %w", pid, err)
	}
	return result == syscall.WAIT_TIMEOUT, nil
}

func terminateProcess(pid int) error {
	h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	if err := syscall.TerminateProcess(h, 1); err != nil {
		return err
	}
	_, err = syscall.WaitForSingleObject(h, 1000)
	return err
}
