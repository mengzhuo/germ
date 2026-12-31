package settingsui

import "testing"

func TestParseColorDocumentedForms(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Color
	}{
		{"#fff", 0xffffffff},
		{"#010203", 0x010203ff},
		{"010203", 0x010203ff},
		{"abc", 0xaabbccff},
		{"rgb(1,2,3)", 0x010203ff},
		{"rgba(1,2,3,0.5)", 0x01020380},
		{"rgba(1,2,3,128)", 0x01020380},
	} {
		got, err := ParseColor(tc.in)
		if err != nil {
			t.Errorf("ParseColor(%q) error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseColor(%q) = %#08x, want %#08x", tc.in, uint32(got), uint32(tc.want))
		}
	}
}
