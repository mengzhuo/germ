// Discovery answers "is it installed"; a probe answers "does it run
// here". They differ: MSYS2's bash, Git Bash included, cannot create its
// shared objects under a restricted token and dies during initialization,
// so a machine can have a bash that no session can run. Probing at
// startup skips such a shell instead of showing a tab that dies at once.
package shell

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// ProbeTimeout is how long a shell gets to start and run the trivial
// command. A healthy one needs a fraction of a second; a broken MSYS2 one
// fails at once, so the timeout is only a guard against a hang.
const ProbeTimeout = 8 * time.Second

// StartsOK reports whether the shell starts and exits cleanly on a
// trivial command within timeout. The command is not interactive and
// shows no window: probing is invisible to the user.
func (s Shell) StartsOK(timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.Path, s.probeArgs()...)
	cmd.Env = append(os.Environ(), s.Env...)
	hideWindow(cmd)
	return cmd.Run() == nil
}

// probeArgs is the trivial command a probe runs: start, do nothing, exit.
func (s Shell) probeArgs() []string {
	switch s.Kind {
	case KindBash:
		return []string{"-c", "exit 0"}
	case KindPowerShell:
		return []string{"-NoProfile", "-NoLogo", "-Command", "exit 0"}
	case KindWSL:
		return []string{"--", "true"}
	default:
		return []string{"/C", "exit 0"}
	}
}

// Auto picks the shell to run from discovery: the first bash that
// actually starts, then Command Prompt. A bash that is installed but
// cannot start is skipped with a note on report, never silently.
//
// Auto is only for shells discovery found. A shell the user named with
// -shell, GERM_SHELL or the settings is used as named, so a broken one is
// reported by the session rather than silently replaced.
func Auto(found []Shell, probe func(Shell) bool, report io.Writer) Shell {
	probed := 0
	for _, s := range found {
		if s.Kind != KindBash {
			continue
		}
		probed++
		if probe(s) {
			return s
		}
		fmt.Fprintf(report, "germ: %s (%s) does not start here; trying the next shell\n", s.Name, s.Path)
	}
	for _, s := range found {
		if s.Kind == KindCmd {
			if probed > 0 {
				fmt.Fprintf(report, "germ: no bash on this machine starts; using Command Prompt\n")
			}
			return s
		}
	}
	// Off Windows, discovery offers the user's POSIX shell; Windows
	// without a cmd.exe is a test's machine, so answer the same way.
	if len(found) > 0 {
		return found[0]
	}
	return Shell{Name: "Command Prompt", Kind: KindCmd, Path: "cmd.exe", Args: []string{"/K", "chcp 65001 >nul"}}
}
