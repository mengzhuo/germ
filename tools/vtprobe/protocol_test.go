package vtprobe

import (
	"bytes"
	"testing"
)

func TestFrameComplete(t *testing.T) {
	for _, complete := range []string{"\x1b[?1;2c", "\x1bP>|x/vt 1\x1b\\"} {
		for i := 0; i < len(complete); i++ {
			ok, err := frameComplete([]byte(complete[:i]))
			if err != nil || ok {
				t.Fatalf("prefix %x: complete=%v err=%v", complete[:i], ok, err)
			}
		}
		ok, err := frameComplete([]byte(complete))
		if err != nil || !ok {
			t.Fatalf("frame %x: complete=%v err=%v", complete, ok, err)
		}
	}
	if _, err := frameComplete([]byte("plain")); err == nil {
		t.Fatal("plain text accepted as a reply frame")
	}
}

func TestReplyValidatorsAndNormalization(t *testing.T) {
	if !validXTVERSION([]byte("\x1bP>|libghostty 1\x1b\\")) || !validDA([]byte("\x1b[?1;2c"), "?") || !validDA([]byte("\x1b[>0;2;0c"), ">") {
		t.Fatal("valid replies rejected")
	}
	got := normalizeText("  keep inner  \r\nsecond\t\r\n\r\n")
	want := "  keep inner\nsecond"
	if got != want || bytes.Equal([]byte(got), []byte("keep inner")) {
		t.Fatalf("normalizeText = %q, want %q", got, want)
	}
}
