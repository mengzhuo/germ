package vtprobe

import (
	"testing"
	"time"
)

const barrier = "\x00germ-vtprobe-barrier\x00"

func TestEngineSmoke(t *testing.T) {
	for _, name := range []string{"ghostty", "x/vt"} {
		t.Run(name, func(t *testing.T) {
			transport := newMemoryTransport()
			engine, err := newEngine(name, transport)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := engine.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := engine.Feed([]byte("ok")); err != nil {
				t.Fatal(err)
			}
			if got := drainT(t, engine, transport.capture); len(got) != 0 {
				t.Fatalf("unexpected reply %x", got)
			}
			if got := normalizeText(engine.Text()); got != "ok" {
				t.Fatalf("text = %q", got)
			}
			if err := engine.Resize(100, 30); err != nil {
				t.Fatal(err)
			}
			cols, rows := engine.Size()
			if cols != 100 || rows != 30 {
				t.Fatalf("size = %dx%d", cols, rows)
			}
		})
	}
}

func drainT(t testing.TB, engine Engine, capture *Capture) []byte {
	t.Helper()
	if err := engine.Send([]byte(barrier)); err != nil {
		t.Fatal(err)
	}
	got, err := capture.Take([]byte(barrier), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
