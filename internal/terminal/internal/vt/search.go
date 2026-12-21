package vt

import govtsearch "github.com/mengzhuo/govt/search"

type SearchStatus int32

const (
	SearchRunning SearchStatus = iota
	SearchFeedRequired
	SearchComplete
)

// Search performs a synchronous, bounded-at-the-call-boundary history search.
type Search struct {
	term     *Terminal
	text     string
	matches  []govtsearch.Match
	selected int
	haveSel  bool
	revision uint64
}

func NewSearch(t *Terminal) (*Search, error) { return &Search{term: t}, nil }
func (s *Search) Free()                      { *s = Search{} }

func (s *Search) SetText(text string) {
	if s.text == text {
		return
	}
	s.text = text
	s.haveSel = false
	s.revision = 0
	s.Feed()
}

func (s *Search) Feed() {
	if s.term == nil || s.term.core == nil {
		s.matches = nil
		return
	}
	if s.revision == s.term.core.Revision() {
		return
	}
	s.matches = govtsearch.FindTerminal(s.term.core, s.text, govtsearch.Options{})
	s.revision = s.term.core.Revision()
	if s.haveSel {
		s.selected = min(s.selected, len(s.matches)-1)
		s.haveSel = len(s.matches) > 0
	}
}

// Tick is complete after Feed because govt search is synchronous.
func (s *Search) Tick() SearchStatus   { return SearchComplete }
func (s *Search) Status() SearchStatus { return SearchComplete }
func (s *Search) Total() int           { return len(s.matches) }

// Selected returns zero for the newest match, as the existing UI expects.
func (s *Search) Selected() (int, bool) {
	if !s.haveSel || len(s.matches) == 0 {
		return 0, false
	}
	return len(s.matches) - 1 - s.selected, true
}

func (s *Search) selection(m govtsearch.Match) (Selection, bool) {
	if s.term == nil || s.term.core == nil {
		return Selection{}, false
	}
	start, ok := s.term.historyRef(m.Row, m.Col)
	if !ok {
		return Selection{}, false
	}
	endCol := m.End - 1
	if endCol < m.Col {
		endCol = m.Col
	}
	end, ok := s.term.historyRef(m.Row, endCol)
	return Selection{start: start, end: end}, ok
}

func (s *Search) SelectedMatch() (Selection, bool) {
	if !s.haveSel || s.selected < 0 || s.selected >= len(s.matches) {
		return Selection{}, false
	}
	return s.selection(s.matches[s.selected])
}

func (s *Search) Select(back bool) bool {
	if len(s.matches) == 0 {
		s.haveSel = false
		return false
	}
	if !s.haveSel {
		s.selected = len(s.matches) - 1
		s.haveSel = true
		return true
	}
	if back {
		s.selected = (s.selected + 1) % len(s.matches)
	} else {
		s.selected = (s.selected - 1 + len(s.matches)) % len(s.matches)
	}
	return true
}

func (s *Search) ViewportMatches(buf []Selection) []Selection {
	buf = buf[:0]
	for _, m := range s.matches {
		if sel, ok := s.selection(m); ok {
			buf = append(buf, sel)
		}
	}
	return buf
}

// ViewportPoint returns viewport coordinates and whether the cell is shown.
func (t *Terminal) ViewportPoint(ref *GridRef) (x, y int, shown bool) {
	if t == nil || t.core == nil || ref == nil {
		return 0, 0, false
	}
	y = ref.row - t.core.TopHistoryRow()
	_, rows := t.core.Size()
	return ref.col, y, y >= 0 && y < rows
}

func (t *Terminal) ScreenRow(ref *GridRef) (int, bool) {
	if t == nil || t.core == nil || ref == nil || ref.row < 0 || ref.row >= t.core.HistoryLen() {
		return 0, false
	}
	return ref.row, true
}

// Ends returns the cells a selection starts and ends at.
func (s *Selection) Ends() (start, end *GridRef) { return &s.start, &s.end }
