package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testVersion = "v0.4.1-0.20261129123930-40d2b3f67a0f"

func TestPrepareUsesVendoredSourceAndCachedMetadata(t *testing.T) {
	root := t.TempDir()
	cache := t.TempDir()
	vendor := filepath.Join(root, "vendor", "github.com", "nsgo-dev", "nsgo")
	upstream := filepath.Join(cache, "github.com", "nsgo-dev", "nsgo@"+testVersion)
	mustWrite(t, filepath.Join(root, "go.mod"), "module germ\n\nrequire github.com/nsgo-dev/nsgo "+testVersion+"\n")
	mustWrite(t, filepath.Join(vendor, "base", "terminal", "terminal.go"), "package terminal\n// Germ local patch\n")
	mustWrite(t, filepath.Join(upstream, "go.mod"), "module github.com/nsgo-dev/nsgo\n\ngo 1.27.3\n")
	mustWrite(t, filepath.Join(upstream, "go.sum"), "example.test/module v1.0.0 h1:local-metadata-only=\n")
	if err := prepare(root, cache); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "tools", "vtprobe", ".nsgo")
	got, err := os.ReadFile(filepath.Join(stage, "base", "terminal", "terminal.go"))
	if err != nil || !strings.Contains(string(got), "Germ local patch") {
		t.Fatalf("staged source = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(stage, "go.sum")); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareDoesNotFallBackToUpstreamSource(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "go.mod"), "module germ\n\nrequire github.com/nsgo-dev/nsgo "+testVersion+"\n")
	mustWrite(t, filepath.Join(root, "vendor", "github.com", "nsgo-dev", "nsgo", "terminal.go"), "package terminal\n")
	if err := prepare(root, t.TempDir()); err == nil || !strings.Contains(err.Error(), "go.mod") {
		t.Fatalf("missing metadata error = %v", err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
