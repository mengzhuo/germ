//go:build windows

package vtprobe

import (
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("GERM_VTPROBE_HELPER") == "1" {
		os.Exit(runConsoleHelper())
	}
	os.Exit(m.Run())
}

func TestConPTYCommand(t *testing.T) {
	for _, name := range []string{"ghostty", "x/vt"} {
		t.Run(name, func(t *testing.T) {
			path, err := exec.LookPath("cmd.exe")
			if err != nil {
				t.Fatal(err)
			}
			session := startPTYSession(t, name, path, []string{path, "/d", "/c", "echo GERM_VTPROBE_COMMAND_OK"}, nil)
			if _, err := session.raw.Take([]byte("GERM_VTPROBE_COMMAND_OK"), 5*time.Second); err != nil {
				t.Fatal(err)
			}
			waitProcess(t, session)
			_ = waitScreen(t, session.engine, "GERM_VTPROBE_COMMAND_OK")
		})
	}
}

func TestConPTYQueriesAndResize(t *testing.T) {
	queryOutcomes := map[string]map[string]bool{}
	for _, name := range []string{"ghostty", "x/vt"} {
		t.Run(name, func(t *testing.T) {
			queries := []struct {
				id    string
				query string
				valid func([]byte) bool
			}{
				{"q1", "\x1b[>q", validXTVERSION},
				{"q2", "\x1b[c", func(p []byte) bool { return validDA(p, "?") }},
				{"q3", "\x1b[>c", func(p []byte) bool { return validDA(p, ">") }},
			}
			for _, query := range queries {
				t.Run(query.id, func(t *testing.T) {
					session := startHelperSession(t, name)
					reply, engineReply := session.query(t, query.id, []byte(query.query))
					delivered := engineReply != nil
					if queryOutcomes[query.id] == nil {
						queryOutcomes[query.id] = map[string]bool{}
					}
					queryOutcomes[query.id][name] = delivered
					if name == "x/vt" && queryOutcomes[query.id]["ghostty"] != delivered {
						t.Errorf("DIFF only one engine received ConPTY reply")
					}
					if !delivered {
						t.Logf("UNSUPPORTED ConPTY did not deliver an emulator reply; helper=%x engine=%x", reply, engineReply)
					} else {
						if !query.valid(reply) || !query.valid(engineReply) {
							t.Errorf("DIFF ConPTY engine=%s helper=%x engine=%x", name, reply, engineReply)
						}
					}
					session.exit(t)
				})
			}
			t.Run("resize-and-unicode", func(t *testing.T) {
				session := startHelperSession(t, name)
				for i, size := range [][2]int{{100, 30}, {40, 10}, {80, 24}} {
					if err := session.engine.Resize(size[0], size[1]); err != nil {
						t.Fatal(err)
					}
					waitPTYSize(t, session, size[0], size[1])
					session.command(t, fmt.Sprintf("WAIT_SIZE s%d %d %d", i, size[0], size[1]))
					status, payload := session.result(t, fmt.Sprintf("s%d", i))
					if status != 'S' || string(payload) != fmt.Sprintf("%d %d", size[0], size[1]) {
						t.Errorf("DIFF ConPTY engine=%s size status=%c payload=%q", name, status, payload)
					}
					cols, rows := session.engine.Size()
					if cols != size[0] || rows != size[1] {
						t.Errorf("DIFF engine size=%dx%d", cols, rows)
					}
				}
				text := []byte("红OK")
				session.command(t, "PRINT p1 "+hex.EncodeToString(text))
				if _, err := session.raw.Take(text, 3*time.Second); err != nil {
					t.Fatal(err)
				}
				if status, payload := session.result(t, "p1"); status != 'P' || len(payload) != 0 {
					t.Fatalf("FAIL print status=%c payload=%x", status, payload)
				}
				_ = waitScreen(t, session.engine, "红OK")
				session.exit(t)
			})
		})
	}
}
