package shell

import (
	"path/filepath"
	"testing"
)

// TestLookupFindsAShell checks that discovery finds at least one program on
// the machine running the tests, which every supported platform has.
func TestLookupFindsAShell(t *testing.T) {
	found := Lookup()
	if len(found) == 0 {
		t.Fatal("Lookup found no shell")
	}
	for _, s := range found {
		if s.Path == "" {
			t.Errorf("a %s shell has no path", s.Name)
		}
		if s.Kind == "" {
			t.Errorf("%s has no kind", s.Path)
		}
	}
}

// TestLookupHonoursOrder checks that a program named first is tried first,
// which is what a configured shell needs.
func TestLookupHonoursOrder(t *testing.T) {
	found := Lookup()
	if len(found) == 0 {
		t.Skip("nothing installed to reorder")
	}
	want := found[len(found)-1].Path
	got := Lookup(want)
	if len(got) == 0 || got[0].Path != want {
		t.Fatalf("Lookup(%q) put %q first", want, got[0].Path)
	}
}

// TestClassifySkipsMissingPrograms checks that a path that is not there is
// not offered.
func TestClassifySkipsMissingPrograms(t *testing.T) {
	if _, ok := classify(t.TempDir() + "/nothing-here/bash.exe"); ok {
		t.Fatal("classify accepted a missing program")
	}
	if _, ok := classify(""); ok {
		t.Fatal("classify accepted an empty path")
	}
}

// TestMSYSSystemReadsTheInstall checks the MSYSTEM an install builds for.
func TestMSYSSystemReadsTheInstall(t *testing.T) {
	root := t.TempDir()
	if got := msysSystem(root); got != "MSYS" {
		t.Errorf("an empty install gave MSYSTEM=%q, want MSYS", got)
	}
	if got := msysSystem(""); got != "MINGW64" {
		t.Errorf("no root gave MSYSTEM=%q, want MINGW64", got)
	}
}

// TestMSYSRootOf finds the root above a bash.
func TestMSYSRootOf(t *testing.T) {
	sep := string(filepath.Separator)
	msys := filepath.Join(sep, "opt", "msys64")
	git := filepath.Join(sep, "Git")
	cases := []struct{ path, want string }{
		{filepath.Join(msys, "usr", "bin", "bash.exe"), msys},
		{filepath.Join(git, "bin", "bash.exe"), git},
	}
	for _, c := range cases {
		if got := msysRootOf(c.path); got != c.want {
			t.Errorf("msysRootOf(%q) = %q, want %q", c.path, got, c.want)
		}
	}
	if got := msysRootOf(filepath.Join(t.TempDir(), "bash.exe")); got != "" {
		t.Errorf("msysRootOf found a root above a bash that is not in bin: %q", got)
	}
}

// TestSortByPreferenceOrder keeps POSIX shells ahead of the Windows ones.
func TestSortByPreferenceOrder(t *testing.T) {
	in := []Shell{{Name: "cmd", Kind: KindCmd}, {Name: "pwsh", Kind: KindPowerShell}, {Name: "bash", Kind: KindBash}}
	got := SortByPreference(in)
	if got[0].Kind != KindBash || got[1].Kind != KindPowerShell || got[2].Kind != KindCmd {
		t.Fatalf("ordered %v", []Kind{got[0].Kind, got[1].Kind, got[2].Kind})
	}
	if in[0].Kind != KindCmd {
		t.Fatal("SortByPreference changed its input")
	}
}
