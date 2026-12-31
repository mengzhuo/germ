// Command germ is a terminal for Windows: a native window that runs your
// Git Bash, MSYS2 or PowerShell in a pseudo-console and draws it with the
// govt terminal emulator.
//
// It builds with CGO_ENABLED=0: the window is Gio (gioui.org/app), which
// draws through its GPU backend on Windows, and govt emulates the terminal in
// pure Go.
//
//	germ                 a session in your home directory
//	germ .               a session in the current directory
//	germ -shellsh C:/msys64/usr/bin/bash.exe
//	germ -shells         what Germ found on this machine
//	germ -selfcheck      prove the emulator and the console without a window
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mengzhuo/germ/internal/terminal"

	"github.com/mengzhuo/germ/internal/app"
	"github.com/mengzhuo/germ/internal/config"
	"github.com/mengzhuo/germ/internal/mcp"
	"github.com/mengzhuo/germ/internal/selfcheck"
	"github.com/mengzhuo/germ/internal/shell"
)

// version is Germ's release version.
const version = "0.5.0"

// homepage is the project's site, shown on the About page.
const homepage = "https://github.com/mengzhuo/germ"

func main() {
	var (
		shellFlag      = flag.String("shell", "", "program a session runs, by path or name")
		argsFlag       = flag.String("args", "", "arguments for the program, space separated")
		dirFlag        = flag.String("dir", "", "directory a session starts in")
		configFlag     = flag.String("config", "", "settings file")
		shellsFlag     = flag.Bool("shells", false, "list the shells found on this machine, then exit")
		checkFlag      = flag.Bool("selfcheck", false, "prove the emulator and the console without a window, then exit")
		writeFlag      = flag.Bool("write-config", false, "write the settings file, then exit")
		themesFlag     = flag.Bool("themes", false, "list the terminal themes, then exit")
		libFlag        = flag.Bool("lib", false, "print the terminal emulator backend in use, then exit")
		dumpFlag       = flag.Bool("dump-config", false, "print the settings in effect, then exit")
		versionFlag    = flag.Bool("version", false, "print the version, then exit")
		mcpFlag        = flag.Bool("mcp", false, "bridge an MCP client's stdio to the running Germ window")
		profileFlag    = flag.String("cpuprofile", "", "write a CPU profile of the window to this file")
		memprofileFlag = flag.String("memprofile", "", "write a heap profile of the window to this file periodically and when it closes")
	)
	flag.Parse()

	if *versionFlag {
		fmt.Println("germ", version, homepage)
		return
	}

	path := *configFlag
	if path == "" {
		p, err := config.Path()
		if err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
		}
		path = p
	}
	cfg := config.Default()
	if path != "" {
		loaded, err := config.LoadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
		}
		cfg = loaded
	}

	// An MCP client reaches the running window through the bridge: no
	// emulator, shell or window of its own.
	if *mcpFlag {
		if path == "" {
			fmt.Fprintln(os.Stderr, "germ: no configuration directory: set GERM_CONFIG or -config so the MCP endpoint can be found")
			os.Exit(1)
		}
		ep, err := mcp.ReadEndpoint(mcpEndpoint(path))
		if err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
			os.Exit(1)
		}
		if err := mcp.Bridge(ep, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *libFlag {
		path, err := terminal.LibraryPath()
		if path != "" {
			fmt.Println(path)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, hint(err))
			os.Exit(1)
		}
		if err := terminal.Load(); err != nil {
			fmt.Fprintln(os.Stderr, hint(err))
			os.Exit(1)
		}
		fmt.Println("loads")
		return
	}

	if *themesFlag {
		names := terminal.GhosttyThemes()
		sort.Strings(names)
		for _, name := range names {
			fmt.Println(name)
		}
		fmt.Printf("\n%d themes: set theme.name, or theme.light and theme.dark\n", len(names))
		return
	}

	// Programs named on the command line or in the settings come first,
	// in that order; discovery fills in the rest.
	var order []string
	for _, p := range []string{os.Getenv("GERM_SHELL"), *shellFlag, cfg.Shell} {
		if p == "" {
			continue
		}
		order = append(order, resolveProgram(p))
	}
	found := shell.Lookup(order...)
	if len(order) > 0 {
		// An explicitly named shell is never silently replaced: if none of the
		// requested programs survived classification, say so instead of falling
		// back to whatever discovery happened to find.
		matched := false
		for _, want := range order {
			for _, s := range found {
				if strings.EqualFold(filepath.Clean(s.Path), filepath.Clean(want)) {
					matched = true
				}
			}
		}
		if !matched {
			fmt.Fprintf(os.Stderr, "germ: no such shell: %s (it is missing or not recognized; it will not be replaced silently)\n", strings.Join(order, ", "))
			os.Exit(1)
		}
	}

	if *shellsFlag {
		listShells(os.Stdout, found, cfg)
		return
	}
	if *writeFlag {
		if len(found) > 0 && cfg.Shell == "" {
			cfg.Shell = found[0].Path
		}
		if path == "" {
			fmt.Fprintln(os.Stderr, "germ: no configuration directory")
			os.Exit(1)
		}
		if err := config.Save(path, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s\n", path)
		return
	}
	if len(found) == 0 {
		fmt.Fprintln(os.Stderr, "germ: no shell found: install Git for Windows, MSYS2 or PowerShell, or name one with -shell")
		os.Exit(1)
	}

	chosen := found[0]
	if len(order) == 0 {
		// Nothing was named explicitly, so discovery's order decides. A
		// discovered bash that is installed but cannot start here is
		// skipped: the first one that runs wins, and Command Prompt is
		// the answer when none does.
		chosen = shell.Auto(found, func(s shell.Shell) bool { return s.StartsOK(shell.ProbeTimeout) }, os.Stderr)
	}
	if *argsFlag != "" {
		chosen.Args = strings.Fields(*argsFlag)
	} else if len(cfg.Args) > 0 {
		chosen.Args = append([]string(nil), cfg.Args...)
	}
	dir := startDir(*dirFlag, cfg.Dir, flag.Args())

	if *dumpFlag {
		if cfg.Shell == "" && len(found) > 0 {
			cfg.Shell = found[0].Path
		}
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}

	// Fail here, once, rather than per session: without the emulator there is
	// no terminal to show.
	if err := terminal.Load(); err != nil {
		fmt.Fprintln(os.Stderr, hint(err))
		os.Exit(1)
	}

	// An XTVERSION answer is a DCS reply, and a shell's line editor does not
	// parse DCS: when the program that asked has already exited, the answer is
	// typed into the command line (" >|govt 0.4.1"). Germ answers only when
	// asked to; GERM_XTVERSION=on restores the protocol behaviour.
	if v := os.Getenv("GERM_XTVERSION"); v != "on" && v != "1" {
		terminal.SetXTVERSIONReply(false)
	}

	if *checkFlag {
		if !selfcheck.Run(os.Stdout, selfcheck.Options{Shells: probe(found, chosen), Dir: dir, Env: cfg.Env, Version: version}) {
			os.Exit(1)
		}
		return
	}

	a := app.New(app.Options{Version: version, Homepage: homepage, Config: cfg, ConfigPath: path, Shell: chosen, Dir: dir, Env: cfg.Env})
	var cleanups []func()
	if err := a.ThemeError(); err != nil {
		fmt.Fprintf(os.Stderr, "germ: %v (using the terminal's own colors, see -themes)\n", err)
	}
	// External control follows the settings; GERM_MCP=off still turns it off.
	// A failure here never keeps the window from opening.
	if cfg.MCPEnabled && os.Getenv("GERM_MCP") != "off" && path != "" {
		endpoint := mcpEndpoint(path)
		if cfg.MCPToken == "" {
			if token, err := config.NewMCPToken(); err == nil {
				cfg.MCPToken = token
				if err := config.Save(path, cfg); err != nil {
					fmt.Fprintf(os.Stderr, "germ: mcp: token not saved: %v\n", err)
				}
			}
		}
		srv := mcp.New(a, mcp.Options{Version: version, Address: cfg.MCPAddress, Token: cfg.MCPToken})
		if err := srv.Start(endpoint); err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v (external control is unavailable; the window runs normally)\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "germ: mcp: external control on %s (endpoint %s; germ -mcp bridges stdio)\n", srv.Address(), endpoint)
			cleanups = append(cleanups, func() { srv.Close(endpoint) })
		}
	}
	if *profileFlag != "" {
		f, err := os.Create(*profileFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "germ: %v\n", err)
		} else {
			if err := pprof.StartCPUProfile(f); err != nil {
				fmt.Fprintf(os.Stderr, "germ: %v\n", err)
			} else {
				cleanups = append(cleanups, func() { pprof.StopCPUProfile(); f.Close() })
			}
		}
	}
	if *memprofileFlag != "" {
		stop, done := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := writeHeapSnapshot(*memprofileFlag); err != nil {
						fmt.Fprintf(os.Stderr, "germ: %v\n", err)
					}
				case <-stop:
					return
				}
			}
		}()
		cleanups = append(cleanups, func() {
			close(stop)
			<-done
			if err := writeHeapSnapshot(*memprofileFlag); err != nil {
				fmt.Fprintf(os.Stderr, "germ: %v\n", err)
			}
		})
	}
	var once sync.Once
	runCleanups := func() {
		once.Do(func() {
			for i := len(cleanups) - 1; i >= 0; i-- {
				cleanups[i]()
			}
		})
	}
	// gio.Main blocks forever on Windows, so cleanup must run from the window's
	// DestroyEvent, not from a defer that only runs if main ever returns.
	if err := a.RunGio(func() { runCleanups(); os.Exit(0) }); err != nil {
		fmt.Fprintf(os.Stderr, "germ: %v\n", err)
	}
	runCleanups()
}

// writeHeapProfile writes a post-GC heap profile, including all allocations.
func writeHeapProfile(path string) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	runtime.GC()
	return pprof.WriteHeapProfile(f)
}

// mcpEndpoint is the file the running window writes its MCP address and
// token to, beside the settings.
func mcpEndpoint(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "mcp.json")
}

// probe is the shells a selfcheck runs: the chosen one first, then the
// others discovery found, at most maxProbe of them so a broken machine
// reports quickly.
func probe(found []shell.Shell, chosen shell.Shell) []shell.Shell {
	const maxProbe = 6
	out := []shell.Shell{chosen}
	for _, sh := range found {
		if len(out) >= maxProbe {
			break
		}
		if sh.Path == chosen.Path {
			continue
		}
		out = append(out, sh)
	}
	return out
}

// hint makes clear that emulator initialization needs no external library
// or writable cache directory.
func hint(err error) string {
	return "germ: the terminal emulator could not initialize: " + err.Error() + "\n" +
		"  govt is built into Germ; no DLL or cache directory is needed.\n" +
		"  germ -lib prints the backend in use"
}

// startDir is where a session starts: the -dir flag, else a directory
// argument such as germ ., else the settings, else the home directory.
func startDir(flagDir, cfgDir string, args []string) string {
	candidates := []string{flagDir}
	if len(args) > 0 {
		candidates = append(candidates, args[0])
	}
	candidates = append(candidates, cfgDir)

	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if abs, err := filepath.Abs(dir); err == nil {
				return abs
			}
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return ""
}

// resolveProgram turns a program name into a path, so a shell named on the
// command line needs no directory.
func resolveProgram(p string) string {
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return p
	}
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}
	if found, err := exec.LookPath(p); err == nil {
		return found
	}
	return p
}

// listShells prints what discovery found and which one Germ would run.
func listShells(out *os.File, found []shell.Shell, cfg config.Config) {
	fmt.Printf("germ %s: %d shell(s)\n", version, len(found))
	for i, s := range found {
		mark := " "
		if i == 0 {
			mark = "*"
		}
		fmt.Printf("%s %-18s %s\n      %s\n", mark, s.Name, s.Kind, s.String())
		if s.Root != "" {
			fmt.Printf("      root: %s\n", s.Root)
		}
	}
	if len(found) == 0 {
		fmt.Println("  none: install Git for Windows or MSYS2, or name one with -shell")
	}
	if cfg.Shell != "" {
		fmt.Printf("  configured: %s\n", cfg.Shell)
	}
}

// writeHeapSnapshot writes the heap profile and the runtime and canvas pool
// counters beside it for the latest snapshot.
func writeHeapSnapshot(path string) error {
	if err := writeHeapProfile(path); err != nil {
		return err
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	workingSet, peakWorkingSet, _ := processMemory()
	f, err := os.Create(path + ".stats")
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "heap_alloc=%d\nheap_sys=%d\nheap_idle=%d\nheap_released=%d\nnext_gc=%d\nnum_gc=%d\ntotal_alloc=%d\ngc_cpu_fraction=%g\nsys=%d\nheap_inuse=%d\nstack_sys=%d\ngc_sys=%d\nother_sys=%d\nworking_set=%d\npeak_working_set=%d\n",
		ms.HeapAlloc, ms.HeapSys, ms.HeapIdle, ms.HeapReleased, ms.NextGC, ms.NumGC, ms.TotalAlloc, ms.GCCPUFraction, ms.Sys, ms.HeapInuse, ms.StackSys, ms.GCSys, ms.OtherSys, workingSet, peakWorkingSet)
	return err
}
