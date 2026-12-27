package server

import (
	"context"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/symbols"
)

// getSymbols returns file i's changed declarations. A language server may have to start for them, so
// they are not part of the file's diff.
func (s *Server) getSymbols(ctx context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.Symbols, error) {
	var i int
	var asked reviewapi.FileScope
	if err := r.Parse(func(p *h.Params) { i, asked = p.Query("i", g.fileIndex), scopeParam(p) }); err != nil {
		return reviewapi.Symbols{}, err
	}
	d, scope, _, err := g.fileDiff(ctx, i, asked)
	if err != nil {
		return reviewapi.Symbols{}, err
	}
	found := symbols.Asker{NoLanguageServers: s.cfg.NoLanguageServers}.Changes(ctx, g.snap, i, d, scope == reviewapi.ScopeSince)
	if err := ctx.Err(); err != nil {
		return reviewapi.Symbols{}, err
	}
	out := reviewapi.Symbols{Unavailable: found.Unavailable, Omitted: found.Omitted, Entries: make([]reviewapi.Symbol, len(found.Entries))}
	for i, c := range found.Entries {
		out.Entries[i] = reviewapi.Symbol{Name: c.Name, Old: (*reviewapi.SymbolSite)(c.Old), New: (*reviewapi.SymbolSite)(c.New)}
	}
	return out, nil
}
