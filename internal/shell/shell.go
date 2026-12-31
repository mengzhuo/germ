// Package shell finds the program a Germ session runs and the environment
// it runs in.
//
// A Germ session is meant to replace Git Bash's, so discovery prefers the
// shells a Git Bash user already has: Git for Windows' bash, then MSYS2's,
// then whatever bash.exe is on PATH, and the Windows shells behind them.
// Discovery itself starts no process, so it is cheap to run at startup and
// in tests; probe.go's StartsOK is the exception, used to check that a
// discovered shell really runs before a window opens on it.
package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Kind is what a shell is, which decides how Germ starts it.
type Kind string

const (
	// KindBash is a POSIX shell from a MSYS2 lineage install: Git for
	// Windows, MSYS2, or a distribution of either.
	KindBash Kind = "bash"
	// KindWSL is a Linux distribution behind wsl.exe.
	KindWSL Kind = "wsl"
	// KindPowerShell is PowerShell 7 or Windows PowerShell.
	KindPowerShell Kind = "powershell"
	// KindCmd is the classic command interpreter.
	KindCmd Kind = "cmd"
)

// Shell is a program a session can run.
type Shell struct {
	// Name labels the session: "Git Bash", "MSYS2 UCRT64".
	Name string
	Kind Kind
	// Path is the absolute path of the program.
	Path string
	// Args are the arguments that make it an interactive login shell.
	Args []string
	// Env is what the session's environment adds to Germ's.
	Env []string
	// Root is the installation root of a MSYS2 lineage install, for the
	// paths beside the shell; empty for the Windows shells.
	Root string
}

// String renders the shell as a session's command line.
func (s Shell) String() string {
	return strings.Join(append([]string{s.Path}, s.Args...), " ")
}

// For returns the shell at path as discovery would name it, reporting false
// when it does not exist or is not a program Germ knows how to start.
func For(path string) (Shell, bool) {
	return classify(path)
}

// Lookup returns the shells installed on this machine, best first, one per
// program.
//
// order lists program paths to try before discovery, from a config file or
// the command line; they keep their order and need not exist, so a
// configured shell that went missing is reported rather than silently
// replaced.
func Lookup(order ...string) []Shell {
	l := &list{}

	// Configured programs first, in the order given.
	for _, path := range order {
		if s, ok := classify(path); ok {
			l.add(s)
		}
	}

	if runtime.GOOS != "windows" {
		if s, ok := classify(posixShell()); ok {
			l.add(s)
		}
		return l.shells
	}

	// The usual install locations first: a Git for Windows or MSYS2
	// install is what a Git Bash user means by "bash", and a bash that
	// happens to be on PATH may be anything.
	for _, root := range gitRoots() {
		l.addGitBash(root)
	}
	for _, root := range msysRoots() {
		l.addMSYS(root)
	}
	// Then a git.exe this process knows or PATH finds: its bash sits in
	// the same installation, wherever that is.
	for _, git := range gitPrograms() {
		l.addGitBash(gitRoot(git))
	}
	// Any other bash on PATH, skipping the WSL stub, which runs nothing
	// without a distribution.
	for _, path := range pathPrograms("bash.exe") {
		if s, ok := classify(path); ok {
			l.add(s)
		}
	}

	// The Windows shells, which always run.
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if path, err := exec.LookPath(name); err == nil {
			l.add(Shell{Name: "PowerShell", Kind: KindPowerShell, Path: path, Args: []string{"-NoLogo"}})
			break
		}
	}
	if path, err := exec.LookPath("cmd.exe"); err == nil {
		l.add(Shell{Name: "Command Prompt", Kind: KindCmd, Path: path, Args: []string{"/K", "chcp 65001 >nul"}})
	}
	if path, err := exec.LookPath("wsl.exe"); err == nil {
		l.add(Shell{Name: "WSL", Kind: KindWSL, Path: path, Args: []string{"--cd", "~"}})
	}
	return l.shells
}

// list collects shells, one per program.
type list struct {
	shells []Shell
	seen   map[string]bool
}

// add appends a shell unless its program is already there.
func (l *list) add(s Shell) {
	if s.Path == "" {
		return
	}
	path := filepath.Clean(s.Path)
	if !exists(path) {
		return
	}
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	key := strings.ToLower(path)
	if l.seen[key] {
		return
	}
	l.seen[key] = true
	s.Path = path
	l.shells = append(l.shells, s)
}

// addGitBash appends the bash of a Git for Windows root.
func (l *list) addGitBash(root string) {
	if root == "" {
		return
	}
	for _, rel := range []string{filepath.Join("bin", "bash.exe"), filepath.Join("usr", "bin", "bash.exe")} {
		if path := filepath.Join(root, rel); exists(path) {
			l.add(newBash(path, root))
			return
		}
	}
}

// addMSYS appends the bash of a MSYS2 root.
func (l *list) addMSYS(root string) {
	path := filepath.Join(root, "usr", "bin", "bash.exe")
	if !exists(path) {
		return
	}
	l.add(newBash(path, root))
}

// classify gives the shell a program path names, guessing its kind from
// the path and its installation root from the layout around it.
func classify(path string) (Shell, bool) {
	if path == "" || !exists(path) {
		return Shell{}, false
	}
	base := strings.ToLower(filepath.Base(path))
	// POSIX shells usually have no .exe suffix; accept both forms.
	bare := strings.TrimSuffix(base, ".exe")
	switch {
	case strings.HasPrefix(bare, "bash") || bare == "sh" || bare == "zsh" || bare == "fish":
		if wslStub(path) {
			// Windows' WSL launcher, which runs nothing without a
			// distribution: wsl.exe is offered instead.
			return Shell{}, false
		}
		root := msysRootOf(path)
		if bare == "bash" {
			return newBash(path, root), true
		}
		args := []string{"--login", "-i"}
		if bare == "sh" {
			args = []string{"-i"}
		}
		return Shell{Name: bare, Kind: KindBash, Path: path,
			Args: args, Env: msysEnv(root), Root: root}, true
	case base == "wsl.exe":
		return Shell{Name: "WSL", Kind: KindWSL, Path: path, Args: []string{"--cd", "~"}}, true
	case strings.HasPrefix(base, "pwsh"), base == "powershell.exe":
		return Shell{Name: "PowerShell", Kind: KindPowerShell, Path: path, Args: []string{"-NoLogo"}}, true
	case base == "cmd.exe":
		return Shell{Name: "Command Prompt", Kind: KindCmd, Path: path, Args: []string{"/K", "chcp 65001 >nul"}}, true
	}
	return Shell{}, false
}

// newBash builds the shell for a MSYS2 lineage bash.
func newBash(path, root string) Shell {
	return Shell{Name: msysName(root), Kind: KindBash, Path: path,
		Args: []string{"--login", "-i"}, Env: msysEnv(root), Root: root}
}

// msysName names a MSYS2 lineage install after what it is.
func msysName(root string) string {
	lower := strings.ToLower(filepath.Clean(root))
	switch {
	case strings.Contains(lower, "msys"):
		return "MSYS2 " + msysSystem(root)
	case filepath.Base(filepath.Clean(root)) == "Git" || strings.Contains(lower, "git"):
		return "Git Bash"
	}
	return "Bash"
}

// msysSystem is the MSYSTEM the install defaults to: the environment it
// builds for, which /etc/profile uses to choose the PATH.
func msysSystem(root string) string {
	if root == "" {
		return "MINGW64"
	}
	for _, system := range []string{"UCRT64", "CLANG64", "CLANGARM64", "MINGW64", "MINGW32", "MSYS"} {
		info, err := os.Stat(filepath.Join(root, strings.ToLower(system)))
		if err == nil && info.IsDir() {
			return system
		}
	}
	return "MSYS"
}

// msysEnv is the environment that makes a MSYS2 lineage bash start where
// the user asked and report its colors.
func msysEnv(root string) []string {
	return []string{
		// Keep the requested directory instead of cd'ing to $HOME.
		"CHERE_INVOKING=1",
		"MSYSTEM=" + msysSystem(root),
		"TERM_PROGRAM=germ",
	}
}

// msysRootOf finds the installation root above a bash: <root>/bin/bash.exe
// or <root>/usr/bin/bash.exe.
func msysRootOf(path string) string {
	dir := filepath.Dir(path)
	if !strings.EqualFold(filepath.Base(dir), "bin") {
		return ""
	}
	parent := filepath.Dir(dir)
	if strings.EqualFold(filepath.Base(parent), "usr") {
		return filepath.Dir(parent)
	}
	return parent
}

// wslStub reports whether a bash.exe is Windows' WSL launcher rather than
// a MSYS2 bash: it lives in System32 or the Windows Store apps folder and
// runs nothing until a distribution is installed.
func wslStub(path string) bool {
	lower := strings.ToLower(filepath.Clean(path))
	for _, dir := range []string{"\\windows\\system32\\", "\\windows\\syswow64\\", "\\windowsapps\\"} {
		if strings.Contains(lower, dir) {
			return true
		}
	}
	return false
}

// gitPrograms lists the git.exe beside this process and those on PATH.
func gitPrograms() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), "git.exe"); exists(p) {
			out = append(out, p)
		}
	}
	out = append(out, pathPrograms("git.exe")...)
	if p, err := exec.LookPath("git"); err == nil {
		out = append(out, p)
	}
	return out
}

// gitRoot finds the installation root of a git.exe: <root>/cmd/git.exe or
// <root>/mingw64/bin/git.exe, as Git for Windows and MSYS2 lay it out.
func gitRoot(git string) string {
	dir := filepath.Dir(git)
	switch strings.ToLower(filepath.Base(dir)) {
	case "cmd":
		root := filepath.Dir(dir)
		if exists(filepath.Join(root, "bin", "bash.exe")) || exists(filepath.Join(root, "usr", "bin", "bash.exe")) {
			return root
		}
	case "bin":
		// <root>/bin/git.exe has its bash beside it, but <root>/mingw64/bin/git.exe
		// needs one more level up: the bash lives in the Git/MSYS2 installation root.
		for range 2 {
			root := filepath.Dir(dir)
			if exists(filepath.Join(root, "bin", "bash.exe")) || exists(filepath.Join(root, "usr", "bin", "bash.exe")) {
				return root
			}
			dir = root
		}
	case "mingw64", "mingw32", "ucrt64", "clang64":
		root := filepath.Dir(dir)
		if exists(filepath.Join(root, "usr", "bin", "bash.exe")) {
			return root
		}
	}
	return ""
}

// gitRoots lists where Git for Windows usually installs.
func gitRoots() []string {
	var roots []string
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432")} {
		if base != "" {
			roots = append(roots, filepath.Join(base, "Git"))
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		roots = append(roots, filepath.Join(local, "Programs", "Git"))
	}
	if profile := os.Getenv("USERPROFILE"); profile != "" {
		roots = append(roots, filepath.Join(profile, "scoop", "apps", "git", "current"))
	}
	return roots
}

// msysRoots lists where MSYS2 usually installs.
func msysRoots() []string {
	roots := []string{"C:" + string(filepath.Separator) + "msys64", "C:" + string(filepath.Separator) + "msys32"}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		roots = append(roots, filepath.Join(local, "Programs", "msys64"))
	}
	if profile := os.Getenv("USERPROFILE"); profile != "" {
		roots = append(roots, filepath.Join(profile, "scoop", "apps", "msys2", "current"))
	}
	return roots
}

// pathPrograms lists every program with that name on PATH, in order.
func pathPrograms(name string) []string {
	var out []string
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		if exists(p) {
			out = append(out, p)
		}
	}
	return out
}

// posixShell is the user's shell where the platform is not Windows.
func posixShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

// exists reports whether path is an existing file.
func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// SortByPreference orders shells by kind, keeping the discovery order
// inside a kind: a POSIX shell first, then PowerShell, cmd and WSL.
func SortByPreference(shells []Shell) []Shell {
	rank := func(k Kind) int {
		switch k {
		case KindBash:
			return 0
		case KindPowerShell:
			return 2
		case KindCmd:
			return 3
		default:
			return 4
		}
	}
	out := slices.Clone(shells)
	slices.SortStableFunc(out, func(a, b Shell) int { return rank(a.Kind) - rank(b.Kind) })
	return out
}
