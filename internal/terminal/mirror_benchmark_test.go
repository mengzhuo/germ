package terminal

import "testing"

func BenchmarkMirrorLineEqual(b *testing.B) {
	l := line{wrap: true, vt: []byte("\x1b[38:2::1:2:3mhello world")}
	sent := l.key()
	b.ReportAllocs()
	for b.Loop() {
		if !mirrorLineEqual(l, sent) {
			b.Fatal("line changed")
		}
	}
}
