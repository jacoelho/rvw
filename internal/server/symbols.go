package server

import (
	"net/http"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/symbols"
)

// getSymbols returns file i's changed declarations. A language server may have to start for them, so
// they are not part of the file's diff.
func (s *Server) getSymbols(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	i, ok := g.fileIndex(w, q.Get("i"))
	if !ok {
		return
	}
	asked, ok := fileScope(w, q)
	if !ok {
		return
	}
	d, scope, _, err := g.fileDiff(r.Context(), i, asked)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found := symbols.Asker{NoLanguageServers: s.cfg.NoLanguageServers}.Changes(r.Context(), g.snap, i, d, scope == reviewapi.ScopeSince)
	if err := r.Context().Err(); err != nil {
		s.fail(w, r, err)
		return
	}
	out := reviewapi.Symbols{Unavailable: found.Unavailable, Omitted: found.Omitted, Entries: make([]reviewapi.Symbol, len(found.Entries))}
	for i, c := range found.Entries {
		out.Entries[i] = reviewapi.Symbol{Name: c.Name, Old: (*reviewapi.SymbolSite)(c.Old), New: (*reviewapi.SymbolSite)(c.New)}
	}
	s.writeJSON(w, out)
}
