// Package selfcheck proves the pieces a Germ window needs, without a
// window: the emulator initializes, a shell starts in a pseudo-console, and
// it answers what is typed.
//
// It runs as germ -selfcheck, so a packaged build and CI can say whether a
// machine can run Germ at all, and which piece failed when it cannot.
package selfcheck

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"github.com/mengzhuo/germ/internal/terminal"

	"github.com/mengzhuo/germ/internal/shell"
)

// Marker is what the shell is told to print. The probe passes once it is a
// line of the screen of its own, so the echo of the command, which also
// holds the marker, does not count.
const Marker = "germ-selfcheck-ok"

// Options configure a run.
type Options struct {
	// Shells are the programs to prove, in the order they are shown.
	Shells []shell.Shell
	// Dir is the directory they start in.
	Dir string
	// Env is added to their environment before Shell.Env.
	Env []string
	// Timeout bounds each step of a probe; zero means 20 seconds.
	Timeout time.Duration
	// Version is printed in the header.
	Version string
}

// Stats report what a probe measured.
type Stats struct {
	// Prompt is how long the shell took to draw its first screen.
	Prompt time.Duration
	// RoundTrip is how long the marker took to reach the screen after it
	// was typed.
	RoundTrip time.Duration
	// Cols and Rows are the size of the screen the program was told.
	Cols, Rows int
}

// Run proves the emulator, then runs every shell it was given, and reports
// whether at least one of them ran.
//
// Probing all of them, rather than the first, is what makes the check
// useful on a machine where one shell cannot start for a reason that is
// not Germ's: an MSYS runtime that a restricted token blocks, say. The
// report names which failed and how, and a machine with one working shell
// passes.
func Run(out io.Writer, opts Options) bool {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	fmt.Fprintf(out, "germ %s selfcheck on %s\n", opts.Version, runtime.GOOS)

	started := time.Now()
	if err := terminal.Load(); err != nil {
		fmt.Fprintf(out, "  emulator  FAIL  %v\n", err)
		return false
	}
	lib, err := terminal.LibraryPath()
	if err != nil {
		fmt.Fprintf(out, "  emulator  FAIL  %v\n", err)
		return false
	}
	fmt.Fprintf(out, "  emulator  ok    %s (loaded in %s)\n", lib, time.Since(started).Round(time.Millisecond))

	if len(opts.Shells) == 0 {
		fmt.Fprintf(out, "  shells    FAIL  none found\n")
		return false
	}
	fmt.Fprintf(out, "  shells    ok    %d found\n", len(opts.Shells))

	passed := 0
	for _, sh := range opts.Shells {
		screen, stats, err := Echo(sh, opts.Dir, opts.Env, timeout)
		if err != nil {
			fmt.Fprintf(out, "  [--]   %-16s %s\n", sh.Name, sh.Path)
			fmt.Fprintf(out, "         %v\n", err)
			for _, line := range strings.Split(screen, "\n") {
				if line = strings.TrimSpace(line); line != "" {
					fmt.Fprintf(out, "         | %s\n", line)
				}
			}
			continue
		}
		passed++
		fmt.Fprintf(out, "  [ok]   %-16s %s\n", sh.Name, sh.Path)
		fmt.Fprintf(out, "         prompt %s, echo round trip %s, screen %dx%d\n",
			stats.Prompt.Round(time.Millisecond), stats.RoundTrip.Round(time.Millisecond), stats.Cols, stats.Rows)
	}

	fmt.Fprintf(out, "  result    %d of %d shells ran a program, drew it and answered a keystroke\n",
		passed, len(opts.Shells))
	if passed == 0 {
		fmt.Fprintf(out, "  hint      a failure above that also happens running the same program by hand is not Germ's\n")
	}
	return passed > 0
}

// Echo starts the shell, waits for it to draw a prompt, types a command
// and waits for its output to reach the screen. It returns what the screen
// held and what it measured, for a report.
func Echo(sh shell.Shell, dir string, env []string, timeout time.Duration) (string, Stats, error) {
	term, err := terminal.New(terminal.Options{
		Command:    append([]string{sh.Path}, sh.Args...),
		Dir:        dir,
		Env:        append(append([]string{}, env...), sh.Env...),
		Scrollback: -1,
	})
	if err != nil {
		return "", Stats{}, fmt.Errorf("terminal.New: %w", err)
	}
	defer term.Close()

	// The program starts at the size of a view, or 80x24 half a second
	// after New when no view shows it.
	term.Resize(100, 30)

	var stats Stats
	stats.Cols, stats.Rows = term.Size()
	started := time.Now()
	if !wait(timeout, func() bool { return strings.TrimSpace(term.Text()) != "" }) {
		return head(term.Text()), stats, errors.New("the program drew nothing: no prompt")
	}
	stats.Prompt = time.Since(started)

	sent := time.Now()
	term.Send([]byte("echo " + Marker + "\r"))
	if !wait(timeout, func() bool { return hasLine(term.Text(), Marker) }) {
		return head(term.Text()), stats, errors.New("the program printed no " + Marker + ": input or output did not reach it")
	}
	stats.RoundTrip = time.Since(sent)

	screen := term.Text()
	term.Send([]byte("exit\r"))
	return tail(screen, 8), stats, nil
}

// wait polls until ok holds or the timeout passes.
func wait(timeout time.Duration, ok func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if ok() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// hasLine reports whether the screen holds a line that is exactly want
// once its carriage returns and spaces are trimmed.
func hasLine(screen, want string) bool {
	for _, line := range strings.Split(screen, "\n") {
		if strings.TrimSpace(strings.TrimSuffix(line, "\r")) == want {
			return true
		}
	}
	return false
}

// head keeps the last lines of a screen, for an error's report.
func head(screen string) string { return tail(screen, 6) }

// tail keeps the last n lines of s.
func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// indent prefixes every non-empty line of s with prefix.
func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
