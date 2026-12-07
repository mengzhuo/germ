package vtprobe

import "github.com/nsgo-dev/nsgo/base/terminal"

type ghostEngine struct {
	term *terminal.Terminal
}

func newGhostEngine(transport Transport) (Engine, error) {
	term, err := terminal.New(terminal.Options{Conn: transport})
	if err != nil {
		return nil, err
	}
	return &ghostEngine{term: term}, nil
}

func (g *ghostEngine) Feed(p []byte) error { g.term.Feed(p); return nil }

func (g *ghostEngine) Send(p []byte) error { g.term.Send(p); return nil }

func (g *ghostEngine) Paste(text string) { g.term.Paste(text) }

func (g *ghostEngine) Resize(cols, rows int) error {
	g.term.Resize(cols, rows)
	return nil
}

func (g *ghostEngine) Size() (int, int) { return g.term.Size() }

func (g *ghostEngine) Text() string { return g.term.Text() }

func (g *ghostEngine) Close() error { return g.term.Close() }
