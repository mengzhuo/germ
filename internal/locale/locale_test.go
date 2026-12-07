package locale

import "testing"

// TestSystemSpeaksALanguageGermKnows checks the fallback is one of ours.
func TestSystemSpeaksALanguageGermKnows(t *testing.T) {
	switch got := System(); got {
	case "en", "zh":
	default:
		t.Fatalf("System() = %q", got)
	}
}
