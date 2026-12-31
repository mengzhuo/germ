package terminal

import "testing"

func BenchmarkTerminalCursorHold(b *testing.B) {
	term := newSnapshotTestTerminal(b, 80, 24)
	term.mu.Lock()
	term.holdCursorLocked()
	term.mu.Unlock()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		term.mu.Lock()
		term.holdCursorLocked()
		term.mu.Unlock()
	}
	b.StopTimer()
	term.mu.Lock()
	term.clearCursorHoldLocked()
	term.mu.Unlock()
}
