package shell

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fixture is a discovery result with one broken and one working bash
// behind it, and the Windows shells at the end.
func fixture() []Shell {
	return []Shell{
		{Name: "Git Bash", Kind: KindBash, Path: `C:\Program Files\Git\bin\bash.exe`},
		{Name: "MSYS2 UCRT64", Kind: KindBash, Path: `C:\msys64\usr\bin\bash.exe`},
		{Name: "PowerShell", Kind: KindPowerShell, Path: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`},
		{Name: "Command Prompt", Kind: KindCmd, Path: `C:\Windows\System32\cmd.exe`},
	}
}

// probeOf makes a probe that answers by program name and records what
// was asked.
func probeOf(working map[string]bool, asked *[]string) func(Shell) bool {
	return func(s Shell) bool {
		*asked = append(*asked, s.Name)
		return working[s.Name]
	}
}

// TestAutoPicksTheFirstBashThatStarts checks that a bash which is
// installed but cannot start is skipped for the next one.
func TestAutoPicksTheFirstBashThatStarts(t *testing.T) {
	var report bytes.Buffer
	var asked []string
	got := Auto(fixture(), probeOf(map[string]bool{"MSYS2 UCRT64": true}, &asked), &report)
	if got.Name != "MSYS2 UCRT64" {
		t.Fatalf("Auto picked %q", got.Name)
	}
	if strings.Join(asked, ",") != "Git Bash,MSYS2 UCRT64" {
		t.Errorf("probed %v", asked)
	}
	if !strings.Contains(report.String(), "Git Bash") {
		t.Errorf("the skipped bash was not reported: %q", report.String())
	}
}

// TestAutoFallsBackToCmd checks that with no bash starting, Command
// Prompt is the answer, and the report says why.
func TestAutoFallsBackToCmd(t *testing.T) {
	var report bytes.Buffer
	got := Auto(fixture(), probeOf(nil, &[]string{}), &report)
	if got.Kind != KindCmd {
		t.Fatalf("Auto picked %q, want Command Prompt", got.Name)
	}
	if !strings.Contains(report.String(), "no bash") {
		t.Errorf("the fallback was not explained: %q", report.String())
	}
}

// TestAutoWithoutBashDoesNotProbe checks that with no bash installed the
// Windows shells are not probed: cmd always runs.
func TestAutoWithoutBashDoesNotProbe(t *testing.T) {
	var report bytes.Buffer
	var asked []string
	got := Auto(fixture()[2:], probeOf(map[string]bool{}, &asked), &report)
	if got.Kind != KindCmd {
		t.Fatalf("Auto picked %q, want Command Prompt", got.Name)
	}
	if len(asked) != 0 {
		t.Errorf("probed %v with no bash to probe", asked)
	}
	if report.Len() != 0 {
		t.Errorf("a quiet choice reported %q", report.String())
	}
}

// TestAutoOffWindowsKeepsThePosixShell checks that where there is no
// cmd.exe, discovery's answer stands.
func TestAutoOffWindowsKeepsThePosixShell(t *testing.T) {
	sh := Shell{Name: "sh", Kind: KindBash, Path: "/bin/sh"}
	got := Auto([]Shell{sh}, func(Shell) bool { return true }, &bytes.Buffer{})
	if got.Path != "/bin/sh" {
		t.Fatalf("Auto picked %q", got.Path)
	}
}

// TestAutoWithNothingFound answers cmd.exe even then.
func TestAutoWithNothingFound(t *testing.T) {
	got := Auto(nil, func(Shell) bool { return false }, &bytes.Buffer{})
	if got.Kind != KindCmd || got.Path != "cmd.exe" {
		t.Fatalf("Auto picked %+v", got)
	}
}

// TestProbeArgs checks the trivial command each kind runs.
func TestProbeArgs(t *testing.T) {
	cases := []struct {
		kind Kind
		want string
	}{
		{KindBash, "-c exit 0"},
		{KindPowerShell, "-NoProfile -NoLogo -Command exit 0"},
		{KindWSL, "-- true"},
		{KindCmd, "/C exit 0"},
	}
	for _, c := range cases {
		s := Shell{Kind: c.kind}
		if got := strings.Join(s.probeArgs(), " "); got != c.want {
			t.Errorf("%s probes with %q, want %q", c.kind, got, c.want)
		}
	}
}

// TestStartsOK runs a real probe: cmd.exe starts on every Windows
// machine, and a program that is not there does not start.
func TestStartsOK(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the probe's known-good shell here is cmd.exe")
	}
	good := Shell{Name: "Command Prompt", Kind: KindCmd, Path: `C:\Windows\System32\cmd.exe`}
	if !good.StartsOK(10 * time.Second) {
		t.Error("cmd.exe did not start")
	}
	bad := Shell{Kind: KindBash, Path: `C:\no\such\bash.exe`}
	if bad.StartsOK(2 * time.Second) {
		t.Error("a missing program started")
	}
}
