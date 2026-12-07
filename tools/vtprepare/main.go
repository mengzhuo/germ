package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var nsgoRequirement = regexp.MustCompile(`(?m)(?:^|[ \t])github\.com/nsgo-dev/nsgo[ \t]+(\S+)`)

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		fatal(fmt.Errorf("go env GOMODCACHE: %w", err))
	}
	if err := prepare(root, strings.TrimSpace(string(out))); err != nil {
		fatal(err)
	}
	fmt.Println("staged Germ's vendored nsgo in tools/vtprobe/.nsgo")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "germ vtprobe: "+err.Error())
	os.Exit(1)
}

func prepare(root, moduleCache string) error {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	match := nsgoRequirement.FindSubmatch(data)
	if len(match) != 2 {
		return fmt.Errorf("nsgo requirement not found in %s", filepath.Join(root, "go.mod"))
	}
	version := string(match[1])
	vendor := filepath.Join(root, "vendor", "github.com", "nsgo-dev", "nsgo")
	info, err := os.Stat(vendor)
	if err != nil {
		return fmt.Errorf("vendored nsgo unavailable at %s: %w", vendor, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("vendored nsgo is not a directory: %s", vendor)
	}
	upstream := filepath.Join(moduleCache, "github.com", "nsgo-dev", "nsgo@"+version)
	metadata := make(map[string][]byte)
	for _, name := range []string{"go.mod", "go.sum"} {
		path := filepath.Join(upstream, name)
		metadata[name], err = os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("cached nsgo metadata %s: %w", path, err)
		}
	}
	stage := filepath.Join(root, "tools", "vtprobe", ".nsgo")
	if err := os.RemoveAll(stage); err != nil {
		return fmt.Errorf("clear only probe staging %s: %w", stage, err)
	}
	if err := copyTree(vendor, stage); err != nil {
		return err
	}
	for name, data := range metadata {
		if err := os.WriteFile(filepath.Join(stage, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func copyTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is not supported in staging: %s", path)
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	out, err := os.Create(destination)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
