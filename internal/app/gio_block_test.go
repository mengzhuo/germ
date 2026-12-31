package app

import "testing"

func TestGioFullBlockRun(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"", false},
		{"█", true},
		{"████", true},
		{"█a█", false},
		{" ", false},
		{"中", false},
	} {
		if got := gioFullBlockRun(tc.text); got != tc.want {
			t.Errorf("gioFullBlockRun(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}
