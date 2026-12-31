package app

import (
	"sync"
	"testing"

	"github.com/mengzhuo/germ/internal/terminal"

	"github.com/mengzhuo/germ/internal/shell"
)

// fakeSession stands in for a terminal: it records what the app does to a
// session without starting a program or needing a window.
type fakeSession struct {
	mu      sync.Mutex
	sent    [][]byte
	closed  bool
	refuse  bool
	lastOpt terminal.Options
}

func (f *fakeSession) Send(p []byte) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, append([]byte(nil), p...))
	return !f.refuse
}

func (f *fakeSession) Text() string { return "" }

func (f *fakeSession) Dir() string { return "" }

func (f *fakeSession) Title() string { return "" }

func (f *fakeSession) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

// counting is an App whose sessions are fake and remembered.
type counting struct {
	*App
	mu       sync.Mutex
	created  []*fakeSession
	failNext bool
}

func newCounting(t *testing.T) *counting {
	t.Helper()
	c := &counting{}
	c.App = New(Options{
		Shell: shell.Shell{Name: "Bash", Kind: shell.KindBash, Path: "/bin/bash"},
		Open: func(o terminal.Options) (Session, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.failNext {
				c.failNext = false
				return nil, errNoShell
			}
			s := &fakeSession{lastOpt: o}
			c.created = append(c.created, s)
			return s, nil
		},
	})
	return c
}

// errNoShell is what a session that could not start reports.
var errNoShell = &sessionError{}

type sessionError struct{}

func (*sessionError) Error() string { return "no shell" }

// TestLastPathElement reads the working directory a shell reports.
func TestLastPathElement(t *testing.T) {
	sep := string([]byte{92})
	cases := []struct {
		title string
		want  string
		ok    bool
	}{
		{"C:/Users/ada/projects/germ", "germ", true},
		{"C:" + sep + "Users" + sep + "ada", "ada", true},
		{"/home/ada/code", "code", true},
		{"C:/Users/ada/", "ada", true},
		{"bash.exe", "", false},
		{"neo@vim", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := lastPathElement(c.title)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("lastPathElement(%q) = %q, %v; want %q, %v", c.title, got, ok, c.want, c.ok)
		}
	}
}

// TestTabViewLabel names a tab: a path by its last element, a title as it
// is, and a session without either by its shell.
func TestTabViewLabel(t *testing.T) {
	dir := tabView{title: "C:/Users/ada/projects/germ", name: "Git Bash"}
	if got := dir.label(0); got != "germ — Git Bash" {
		t.Errorf("a directory title gave %q", got)
	}
	titled := tabView{title: "vim README.md", name: "Git Bash"}
	if got := titled.label(0); got != "vim README.md" {
		t.Errorf("a program title gave %q", got)
	}
	untitled := tabView{name: "Git Bash"}
	if got := untitled.label(2); got != "Git Bash" {
		t.Errorf("a titleless tab gave %q", got)
	}
	exited := tabView{name: "Bash", exited: true}
	if got := exited.label(0); got != "Bash (exited)" {
		t.Errorf("an exited tab gave %q", got)
	}
	long := tabView{title: "0123456789012345678901234567890123456789", name: "Bash"}
	if got := []rune(long.label(0)); len(got) != 28 || got[27] != '…' {
		t.Errorf("a long title gave %q, %d runes", string(got), len(got))
	}
}

// TestOpenAddsAndActivates checks that a new session becomes the one shown.
func TestOpenAddsAndActivates(t *testing.T) {
	c := newCounting(t)
	c.Open()
	if tabs, active := c.snapshot(); len(tabs) != 1 || active != 0 {
		t.Fatalf("first session: %d tabs, active %d", len(tabs), active)
	}
	c.Open()
	if tabs, active := c.snapshot(); len(tabs) != 2 || active != 1 {
		t.Fatalf("second session: %d tabs, active %d", len(tabs), active)
	}
}

// TestFailedOpenAddsNothing checks that a shell that cannot start leaves no
// empty tab behind.
func TestFailedOpenAddsNothing(t *testing.T) {
	c := newCounting(t)
	c.mu.Lock()
	c.failNext = true
	c.mu.Unlock()
	c.Open()
	if tabs, active := c.snapshot(); len(tabs) != 0 || active != -1 {
		t.Fatalf("after a failed open: %d tabs, active %d", len(tabs), active)
	}
}

// TestCloseActiveEndsTheProgram checks that closing a tab closes its
// program and selects its neighbour.
func TestCloseActiveEndsTheProgram(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.Open()
	c.mu.Lock()
	second := c.created[1]
	c.mu.Unlock()

	c.CloseActive()
	if !second.closed {
		t.Error("the closed tab's session kept running")
	}
	if tabs, active := c.snapshot(); len(tabs) != 1 || active != 0 {
		t.Fatalf("after closing: %d tabs, active %d", len(tabs), active)
	}
}

// TestCloseActiveOnTheLastTabLeavesNone checks the last session closing.
func TestCloseActiveOnTheLastTabLeavesNone(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.CloseActive()
	if tabs, active := c.snapshot(); len(tabs) != 0 || active != -1 {
		t.Fatalf("after closing the only session: %d tabs, active %d", len(tabs), active)
	}
	// Closing again is harmless.
	c.CloseActive()
}

// TestActivateChecksTheIndex checks that a button for a tab that is gone
// does nothing.
func TestActivateChecksTheIndex(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.Activate(3)
	c.Activate(-1)
	if _, active := c.snapshot(); active != 0 {
		t.Fatalf("active is %d, want 0", active)
	}
}

// TestCycleWrapsAround walks the tabs both ways.
func TestCycleWrapsAround(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.Open()
	c.Open()

	c.Cycle(1)
	if _, active := c.snapshot(); active != 0 {
		t.Errorf("from the last tab, next went to %d, want 0", active)
	}
	c.Cycle(-1)
	if _, active := c.snapshot(); active != 2 {
		t.Errorf("from the first tab, previous went to %d, want 2", active)
	}
	c.Cycle(2)
	if _, active := c.snapshot(); active != 1 {
		t.Errorf("two forward from 2 went to %d, want 1", active)
	}
}

// TestCycleWithOneTabDoesNothing checks that Ctrl+Tab with one tab does not
// redraw for nothing.
func TestCycleWithOneTabDoesNothing(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.Cycle(1)
	if _, active := c.snapshot(); active != 0 {
		t.Fatalf("active is %d, want 0", active)
	}
}

// TestTitleReachesTheTab checks the callback a program's title arrives on.
func TestTitleReachesTheTab(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.mu.Lock()
	s := c.created[0]
	c.mu.Unlock()

	s.lastOpt.OnTitle("vim notes.md")
	tabs, _ := c.snapshot()
	if len(tabs) != 1 || tabs[0].title != "vim notes.md" {
		t.Fatalf("tab title is %q", tabs[0].title)
	}
	if got := tabs[0].label(0); got != "vim notes.md" {
		t.Errorf("label is %q", got)
	}
}

// TestExitIsRecordedOnce checks that a session that ended says so, once.
func TestExitIsRecordedOnce(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.mu.Lock()
	s := c.created[0]
	c.mu.Unlock()

	s.lastOpt.OnExit(0)
	s.lastOpt.OnExit(0)
	tabs, _ := c.snapshot()
	if len(tabs) != 1 || !tabs[0].exited {
		t.Fatal("the tab does not say the program ended")
	}
	if got := tabs[0].label(0); got != "Bash (exited)" {
		t.Errorf("label is %q", got)
	}
}

// TestEnvironmentIsShellFirst checks the order the environment is built in:
// the app's additions, then the shell's own.
func TestEnvironmentIsShellFirst(t *testing.T) {
	a := New(Options{
		Env:   []string{"A=1"},
		Shell: shell.Shell{Name: "Bash", Env: []string{"B=2"}},
	})
	got := a.env()
	if len(got) != 2 || got[0] != "A=1" || got[1] != "B=2" {
		t.Fatalf("env is %v", got)
	}
}

// TestCloseIsIdempotent checks that closing an app twice is safe, as the
// window and the engine both may.
func TestCloseIsIdempotent(t *testing.T) {
	c := newCounting(t)
	c.Open()
	c.mu.Lock()
	s := c.created[0]
	c.mu.Unlock()

	c.Close()
	c.Close()
	if !s.closed {
		t.Error("closing the app did not close its session")
	}
	if tabs, active := c.snapshot(); len(tabs) != 0 || active != -1 {
		t.Fatalf("closed app has %d sessions and active %d", len(tabs), active)
	}
}

// TestOpenAfterCloseStartsNothing checks that a late Open, from a key press
// racing the window closing, does not leave a session running.
func TestOpenAfterCloseStartsNothing(t *testing.T) {
	c := newCounting(t)
	c.Close()
	c.Open()
	if tabs, _ := c.snapshot(); len(tabs) != 0 {
		t.Fatalf("%d sessions started after close", len(tabs))
	}
}
