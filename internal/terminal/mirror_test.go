package terminal

import "testing"

func TestMirrorLineEqual(t *testing.T) {
	l := line{wrap: true, vt: []byte("styled text")}
	sent := l.key()
	if !mirrorLineEqual(l, sent) {
		t.Fatal("identical line changed")
	}
	l.wrap = false
	if mirrorLineEqual(l, sent) {
		t.Fatal("wrap change was ignored")
	}
	l.wrap = true
	l.vt = append([]byte(nil), l.vt...)
	l.vt[0]++
	if mirrorLineEqual(l, sent) {
		t.Fatal("VT change was ignored")
	}
	if mirrorLineEqual(l, nil) {
		t.Fatal("nil sent line compared equal")
	}
	if mirrorLineEqual(line{wrap: true}, (line{}).key()) {
		t.Fatal("empty VT wrap change was ignored")
	}
	if mirrorLineEqual(line{}, []byte{}) {
		t.Fatal("non-nil empty sent line compared equal")
	}
}
