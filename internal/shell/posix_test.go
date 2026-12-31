package shell

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyPOSIXShells(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"sh", "zsh", "bash", "fish"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		s, ok := For(path)
		if !ok {
			t.Errorf("For(%q) did not recognize a POSIX shell", name)
			continue
		}
		if s.Kind != KindBash || s.Path == "" {
			t.Errorf("For(%q) = %+v", name, s)
		}
	}
}

func TestGitRootAboveArchBin(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"cmd", "bin", filepath.Join("usr", "bin")} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// gitRoot decides from the existence of a bash next to the install root.
	if err := os.WriteFile(filepath.Join(root, "usr", "bin", "bash.exe"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(root, "mingw64", "bin", "git.exe")
	if err := os.MkdirAll(filepath.Dir(git), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(git, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := gitRoot(filepath.Join(root, "mingw64", "bin", "git.exe")); got != root {
		t.Errorf("arch/bin layout root = %q, want %q", got, root)
	}
}
