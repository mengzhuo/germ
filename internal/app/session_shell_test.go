package app

import (
	"testing"

	"github.com/mengzhuo/germ/internal/shell"
)

func TestNewSessionUsesConfiguredShellArgsAndDir(t *testing.T) {
	c := newCounting(t)
	c.cfg.Shell = "" // fall back to the discovered shell path
	c.cfg.Args = []string{"-NoLogo", "-Command", "echo hi"}
	c.cfg.Dir = "C:/tmp/custom"
	c.opts.Shell = shell.Shell{Name: "Bash", Kind: shell.KindBash, Path: "/bin/bash", Args: []string{"--login"}}
	c.opts.Dir = "/home/default"
	if _, err := c.OpenSession(); err != nil {
		t.Fatal(err)
	}
	opt := c.created[0].lastOpt
	if len(opt.Command) != 4 || opt.Command[1] != "-NoLogo" || opt.Command[3] != "echo hi" {
		t.Fatalf("command = %v", opt.Command)
	}
	if opt.Dir != "C:/tmp/custom" {
		t.Fatalf("dir = %q", opt.Dir)
	}
}
