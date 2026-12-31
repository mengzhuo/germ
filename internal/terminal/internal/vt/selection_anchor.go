package vt

// rowIdentity returns the logical line ID of a history row and the physical
// offset of that row within its soft-wrapped logical line.
func (t *Terminal) rowIdentity(row int) (uint64, int) {
	if t == nil || t.core == nil || row < 0 || row >= t.core.HistoryLen() {
		return 0, 0
	}
	id := t.core.RowID(row)
	offset := 0
	for row-offset-1 >= 0 && t.core.RowID(row-offset-1) == id {
		offset++
	}
	return id, offset
}

// rowForIdentity maps a logical line ID and physical offset back to the row
// that holds the same content after scrolling, eviction or reflow.
func (t *Terminal) rowForIdentity(id uint64, offset int) (int, bool) {
	if t == nil || t.core == nil || id == 0 {
		return 0, false
	}
	for row := 0; row < t.core.HistoryLen(); row++ {
		if t.core.RowID(row) != id {
			continue
		}
		target := row + offset
		if target < t.core.HistoryLen() && t.core.RowID(target) == id {
			return target, true
		}
		return 0, false
	}
	return 0, false
}
