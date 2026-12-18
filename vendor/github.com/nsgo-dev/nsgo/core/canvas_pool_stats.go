package core

import "sync/atomic"

// Canvas pool counters are diagnostics for the canvas drawing buffer reuse,
// read by -memprofile snapshots through CanvasPoolStats.
var canvasPoolHits, canvasPoolMisses, canvasPoolGrow, canvasPoolFull atomic.Uint64

// CanvasPoolStats is the number of canvas redraws that reused an idle pooled
// drawing and those that had to allocate one.
type CanvasPoolCounts struct {
	Hits, Misses uint64
	// Grow counts misses while the pool could still grow; Full counts misses
	// when every pooled drawing was in use.
	Grow, Full uint64
}

// CanvasPoolStats returns the pool reuse counters since the process started.
func CanvasPoolStats() CanvasPoolCounts {
	return CanvasPoolCounts{Hits: canvasPoolHits.Load(), Misses: canvasPoolMisses.Load(), Grow: canvasPoolGrow.Load(), Full: canvasPoolFull.Load()}
}
