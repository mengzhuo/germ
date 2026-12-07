package vt

// RGB is a 24-bit color.
type RGB struct{ R, G, B uint8 }

// Scrollbar describes the rows of the screen and its scrollback, the first
// row of the viewport and how many rows it shows.
type Scrollbar struct {
	Total, Offset, Len uint64
}

// GridRef identifies a cell in screen-history coordinates. Revision prevents
// a reference from silently being reused for unrelated terminal state.
type GridRef struct {
	row, col int
	revision uint64
}

// Selection is an inclusive range of terminal cells.
type Selection struct {
	start, end GridRef
	rectangle  bool
}

// RowID identifies a logical line across scrolling and reflow.
type RowID struct{ bits [2]uint64 }

func clamp16(v int) int { return max(1, min(v, 0xFFFF)) }
