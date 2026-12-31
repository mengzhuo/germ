package vt

import (
	"bytes"
	"runtime"
	"testing"
)

func TestWriteSemanticUnterminatedIsBounded(t *testing.T) {
	var events []SemanticPrompt
	term, err := NewTerminal(80, 24, Effects{SemanticPrompt: func(ev SemanticPrompt) {
		events = append(events, ev)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollback(-1)
	term.Write([]byte("\x1b]133;A"))
	before := heapAllocForSemanticTest()
	chunk := bytes.Repeat([]byte("x"), 4096)
	for range 1600 {
		term.Write(chunk)
	}
	after := heapAllocForSemanticTest()
	if got := len(term.oscPending); got > oscPendingLimit {
		t.Fatalf("pending = %d, exceeds limit %d", got, oscPendingLimit)
	}
	if delta := after - before; delta > 1<<20 {
		t.Fatalf("heap grew %.2f MiB after unterminated OSC", float64(delta)/(1<<20))
	}
	if len(events) != 0 {
		t.Fatalf("unterminated sequence produced %d events", len(events))
	}
}

func TestWriteSemanticChunkedBoundaries(t *testing.T) {
	var events []SemanticPrompt
	term, err := NewTerminal(80, 24, Effects{SemanticPrompt: func(ev SemanticPrompt) {
		events = append(events, ev)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollback(-1)
	term.Write([]byte("\x1b]133;"))
	term.Write([]byte("A\x07"))
	term.Write([]byte("\x1b]133;D;42\x07"))
	if len(events) != 2 {
		t.Fatalf("events = %+v, want 2", events)
	}
	if events[0].Kind != SemanticPromptStart || events[1].Kind != SemanticCommandEnd {
		t.Fatalf("event kinds = %v, %v", events[0].Kind, events[1].Kind)
	}
	if !events[1].HasExitCode || events[1].ExitCode != 42 {
		t.Fatalf("exit code = %+v", events[1])
	}
}

func TestWriteSemanticOverflowThenValid(t *testing.T) {
	var events []SemanticPrompt
	term, err := NewTerminal(80, 24, Effects{SemanticPrompt: func(ev SemanticPrompt) {
		events = append(events, ev)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.SetScrollback(-1)
	term.Write([]byte("\x1b]133;A"))
	for range 20 {
		term.Write(bytes.Repeat([]byte("x"), 4096))
	}
	term.Write([]byte("\x1b]133;B\x07"))
	if len(events) != 1 || events[0].Kind != SemanticInputStart {
		t.Fatalf("events after overflow = %+v", events)
	}
}

func BenchmarkWriteSemanticUnterminated(b *testing.B) {
	term, err := NewTerminal(80, 24, Effects{SemanticPrompt: func(SemanticPrompt) {}})
	if err != nil {
		b.Fatal(err)
	}
	defer term.Free()
	term.SetScrollback(-1)
	term.Write([]byte("\x1b]133;A"))
	chunk := bytes.Repeat([]byte("x"), 4096)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		term.Write(chunk)
	}
}

func heapAllocForSemanticTest() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
