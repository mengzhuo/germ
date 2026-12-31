package vt

import (
	"bytes"
	"strconv"

	"github.com/mengzhuo/govt"
)

// SemanticPromptKind identifies an OSC 133 shell integration boundary.
type SemanticPromptKind int32

const (
	SemanticPromptStart SemanticPromptKind = 1
	SemanticInputStart  SemanticPromptKind = 2
	SemanticOutputStart SemanticPromptKind = 3
	SemanticCommandEnd  SemanticPromptKind = 4
)

// SemanticPromptPromptKind identifies the kind of prompt in OSC 133;A.
type SemanticPromptPromptKind int32

const (
	SemanticPromptPrimary   SemanticPromptPromptKind = 0
	SemanticPromptSecondary SemanticPromptPromptKind = 1
)

// SemanticPrompt is an OSC 133 boundary reported during Write.
type SemanticPrompt struct {
	Kind        SemanticPromptKind
	PromptKind  SemanticPromptPromptKind
	Command     string
	ExitCode    int
	HasExitCode bool
}

var oscSemanticPrefix = []byte("\x1b]133;")

// oscPendingLimit bounds an unterminated OSC 133 sequence. When it is
// exceeded, the sequence is aborted with CAN so govt discards it silently
// instead of retaining an unbounded buffer.
const oscPendingLimit = 64 << 10

// writeSemantic feeds p to govt in bounded chunks, calling the semantic prompt
// effect after each complete OSC 133 boundary. Split sequences are held only
// up to oscPendingLimit, then aborted rather than growing without limit.
func (t *Terminal) writeSemantic(p []byte) {
	if t.effects.SemanticPrompt == nil {
		_, _ = t.core.Write(p)
		return
	}
	for len(p) > 0 {
		n := min(len(p), oscPendingLimit)
		t.writeSemanticChunk(p[:n])
		p = p[n:]
	}
}

func (t *Terminal) writeSemanticChunk(p []byte) {
	if len(t.oscPending) > 0 {
		t.oscPending = append(t.oscPending, p...)
		p = t.oscPending
		// p now owns the bytes; clear the logical pending length so completed
		// sequences cannot be emitted again on the next chunk.
		t.oscPending = t.oscPending[:0]
	}
	for len(p) > 0 {
		start := bytes.Index(p, oscSemanticPrefix)
		if start < 0 {
			_, _ = t.core.Write(p)
			t.oscPending = t.oscPending[:0]
			return
		}
		end := semanticEnd(p[start:])
		if end < 0 {
			if start > 0 {
				_, _ = t.core.Write(p[:start])
			}
			tail := p[start:]
			if len(t.oscPending)+len(tail) > oscPendingLimit {
				// CAN aborts the OSC without dispatching it, clearing both this
				// pending buffer and govt's own bounded parser buffer.
				_, _ = t.core.Write(t.oscPending)
				_, _ = t.core.Write(tail)
				_, _ = t.core.Write([]byte{0x18})
				t.oscPending = t.oscPending[:0]
				return
			}
			t.oscPending = append(t.oscPending[:0], tail...)
			return
		}
		if start > 0 {
			_, _ = t.core.Write(p[:start])
		}
		seq := p[start : start+end]
		_, _ = t.core.Write(seq)
		if ev, ok := parseSemantic(seq); ok {
			t.effects.SemanticPrompt(ev)
		}
		p = p[start+end:]
	}
}

// semanticEnd returns the length of the OSC 133 sequence at the start of b,
// or -1 when it has no terminator yet.
func semanticEnd(b []byte) int {
	for i := len(oscSemanticPrefix); i < len(b); i++ {
		if b[i] == 0x07 {
			return i + 1
		}
		if b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\' {
			return i + 2
		}
		if b[i] == 0x1b && i+1 >= len(b) {
			return -1
		}
	}
	return -1
}

// parseSemantic reads the mark and its parameters from an OSC 133 sequence.
func parseSemantic(seq []byte) (SemanticPrompt, bool) {
	body := seq[len(oscSemanticPrefix):]
	if i := bytes.IndexByte(body, 0x07); i >= 0 {
		body = body[:i]
	}
	if i := bytes.Index(body, []byte("\x1b\\")); i >= 0 {
		body = body[:i]
	}
	if len(body) == 0 {
		return SemanticPrompt{}, false
	}
	p := body[1:]
	p = bytes.TrimPrefix(p, []byte(";"))
	switch body[0] {
	case 'A', 'N':
		ev := SemanticPrompt{Kind: SemanticPromptStart, PromptKind: SemanticPromptPrimary}
		if bytes.Contains(p, []byte("k=r")) {
			ev.PromptKind = SemanticPromptSecondary
		}
		return ev, true
	case 'B':
		return SemanticPrompt{Kind: SemanticInputStart}, true
	case 'C':
		return SemanticPrompt{Kind: SemanticOutputStart, Command: semanticCommand(p)}, true
	case 'D':
		ev := SemanticPrompt{Kind: SemanticCommandEnd}
		if n, err := strconv.Atoi(string(p)); err == nil {
			ev.ExitCode, ev.HasExitCode = n, true
		}
		return ev, true
	}
	return SemanticPrompt{}, false
}

// semanticCommand reads a command from C's parameters, "cmdline=" or plain.
func semanticCommand(p []byte) string {
	if i := bytes.Index(p, []byte("cmdline=")); i >= 0 {
		value := p[i+len("cmdline="):]
		if j := bytes.IndexByte(value, ';'); j >= 0 {
			value = value[:j]
		}
		return string(value)
	}
	return string(p)
}

// ScreenRowInfo returns how screen row y, scrollback included, belongs to a
// shell prompt, and whether it soft-wraps into the next.
func (t *Terminal) ScreenRowInfo(y int) (RowPrompt, bool) {
	if t == nil || t.core == nil || y < 0 || y >= t.core.HistoryLen() {
		return NoPrompt, false
	}
	switch t.core.RowPrompt(y) {
	case govt.SemanticPromptStartKind:
		return PromptStart, t.core.HistoryRowWrapped(y)
	case govt.SemanticPromptContinuation:
		return PromptContinuation, t.core.HistoryRowWrapped(y)
	}
	return NoPrompt, t.core.HistoryRowWrapped(y)
}
