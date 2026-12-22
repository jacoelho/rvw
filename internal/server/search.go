package server

import (
	"net/http"
	"strings"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

// getSearch searches the changed files' shown sides for the text q (REQ-NAV-007). q must be given
// once and be valid search text; it is checked before a slot is taken.
func (s *Server) getSearch(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()["q"]
	if len(q) != 1 {
		http.Error(w, "q must be given once", http.StatusBadRequest)
		return
	}
	text, err := source.NewSearchText(q[0])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err = s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	res, err := g.snap.Search(r.Context(), text)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := reviewapi.SearchResult{Matches: make([]reviewapi.SearchMatch, 0, len(res.Matches)), Truncated: res.Truncated}
	for _, m := range res.Matches {
		side := reviewapi.Old
		if m.NewSide {
			side = reviewapi.New
		}
		out.Matches = append(out.Matches, reviewapi.SearchMatch{
			File:     m.File,
			Side:     side,
			Line:     m.Line,
			Before:   strings.ToValidUTF8(m.Before, "�"),
			Match:    strings.ToValidUTF8(m.Matched, "�"),
			After:    strings.ToValidUTF8(m.After, "�"),
			CutStart: m.CutStart,
			CutEnd:   m.CutEnd,
		})
	}
	s.writeJSON(w, out)
}
