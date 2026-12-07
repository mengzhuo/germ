package vtprobe

import (
	"fmt"
	"strings"
	"testing"
)

func forEachEngine(t *testing.T, run func(t *testing.T, name string, engine Engine, transport *memoryTransport)) {
	t.Helper()
	for _, name := range []string{"ghostty", "x/vt"} {
		t.Run(name, func(t *testing.T) {
			transport := newMemoryTransport()
			engine, err := newEngine(name, transport)
			if err != nil {
				t.Fatalf("FAIL probe setup: %v", err)
			}
			t.Cleanup(func() {
				if err := engine.Close(); err != nil {
					t.Errorf("FAIL probe close: %v", err)
				}
			})
			run(t, name, engine, transport)
		})
	}
}

func TestProtocolQueries(t *testing.T) {
	cases := []struct {
		name  string
		query string
		valid func([]byte) bool
	}{
		{"xtversion-default", "\x1b[>q", validXTVERSION},
		{"xtversion-zero", "\x1b[>0q", validXTVERSION},
		{"da1", "\x1b[c", func(p []byte) bool { return validDA(p, "?") }},
		{"da2", "\x1b[>c", func(p []byte) bool { return validDA(p, ">") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
				if err := engine.Feed([]byte(tc.query)); err != nil {
					t.Fatalf("FAIL feed: %v", err)
				}
				got := drainT(t, engine, transport.capture)
				if !tc.valid(got) {
					t.Errorf("DIFF engine=%s reply=%x", name, got)
					return
				}
				if text := normalizeText(engine.Text()); text != "" {
					t.Errorf("DIFF engine=%s query leaked to screen=%q", name, text)
					return
				}
				t.Logf("PASS engine=%s reply=%x", name, got)
			})
		})
	}
}

func TestFragmentedInput(t *testing.T) {
	cases := []struct {
		name, input, want string
		validReply        func([]byte) bool
	}{
		{"text-csi-osc", "plain 红 e\u0301 \x1b[31mred\x1b[0m\x1b]0;probe\x07\x1b[c", "plain 红 e\u0301 red", func(p []byte) bool { return validDA(p, "?") }},
		{"xtversion-response", "\x1b[>q", "", validXTVERSION},
		{"dcs-input", "\x1bP>|fragmented\x1b\\D", "D", func(p []byte) bool { return len(p) == 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, size := range []int{len(tc.input), 1} {
				t.Run(fmt.Sprintf("chunk-%d", size), func(t *testing.T) {
					forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
						for start := 0; start < len(tc.input); start += size {
							end := min(start+size, len(tc.input))
							if err := engine.Feed([]byte(tc.input[start:end])); err != nil {
								t.Fatalf("FAIL feed at %d: %v", start, err)
							}
						}
						got := drainT(t, engine, transport.capture)
						if !tc.validReply(got) {
							t.Errorf("DIFF fragmented reply engine=%s reply=%x", name, got)
						}
						if text := normalizeText(engine.Text()); text != tc.want {
							t.Errorf("DIFF fragmented screen engine=%s got=%q want=%q", name, text, tc.want)
						}
					})
				})
			}
		})
	}
}

func TestScreenBehavior(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"sgr-unicode", "A\x1b[31m红\x1b[0mB e\u0301 \x1b[1mX\x1b[0m", "A红B e\u0301 X"},
		{"alternate-screen-restore", "MAIN\r\n\x1b[?1049hALT\x1b[?1049l", "MAIN"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
				if err := engine.Feed([]byte(tc.input)); err != nil {
					t.Fatal(err)
				}
				_ = drainT(t, engine, transport.capture)
				if got := normalizeText(engine.Text()); got != tc.want {
					t.Errorf("DIFF engine=%s screen=%q want=%q", name, got, tc.want)
				}
			})
		})
	}
}

func TestResizeReflow(t *testing.T) {
	forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
		line := "1234567890ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmn"
		unicodeSuffix := "\n红e\u0301"
		if err := engine.Feed([]byte("\x1b[2J\x1b[H" + line + "\r\n红e\u0301")); err != nil {
			t.Fatal(err)
		}
		steps := []struct {
			cols, rows int
			visible    string
		}{
			{40, 10, line[:40] + "\n" + line[40:]},
			{100, 30, line},
			{80, 24, line},
		}
		for _, step := range steps {
			if err := engine.Resize(step.cols, step.rows); err != nil {
				t.Fatal(err)
			}
			cols, rows := engine.Size()
			if cols != step.cols || rows != step.rows {
				t.Errorf("DIFF engine=%s size=%dx%d want=%dx%d", name, cols, rows, step.cols, step.rows)
			}
			want := step.visible + unicodeSuffix
			if name == "ghostty" {
				// Public Text joins soft-wrapped rows. Check logical content and
				// size here; visual Ghostty rows are outside this adapter's API.
				want = line + unicodeSuffix
			}
			if got := normalizeText(engine.Text()); got != want {
				t.Errorf("DIFF engine=%s reflow=%q want=%q", name, got, want)
			}
		}
	})
}

func TestBracketedPaste(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled-%t", enabled), func(t *testing.T) {
			forEachEngine(t, func(t *testing.T, name string, engine Engine, transport *memoryTransport) {
				if enabled {
					if err := engine.Feed([]byte("\x1b[?2004h")); err != nil {
						t.Fatal(err)
					}
					_ = drainT(t, engine, transport.capture)
				}
				engine.Paste("a\nb")
				got := string(drainT(t, engine, transport.capture))
				want := "a\nb"
				if enabled {
					want = "\x1b[200~a\nb\x1b[201~"
				}
				if got != want {
					t.Errorf("DIFF engine=%s paste=%q want=%q", name, got, want)
				}
				if strings.Contains(normalizeText(engine.Text()), "200~") {
					t.Errorf("DIFF engine=%s paste control leaked", name)
				}
			})
		})
	}
}
