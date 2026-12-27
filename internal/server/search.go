package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

// getSearch searches the changed files' shown sides for the text q (REQ-NAV-007). q must be given
// once and be valid search text; it is checked before a slot is taken.
func (s *Server) getSearch(ctx context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.SearchResult, error) {
	var texts []source.SearchText
	if err := r.Parse(func(p *h.Params) { texts = p.QueryAll("q", source.NewSearchText) }); err != nil {
		return reviewapi.SearchResult{}, err
	}
	if len(texts) != 1 {
		return reviewapi.SearchResult{}, refuse(http.StatusBadRequest, "q must be given once")
	}
	if err := s.acquire(ctx); err != nil {
		return reviewapi.SearchResult{}, err
	}
	defer s.release()
	res, err := g.snap.Search(ctx, texts[0])
	if err != nil {
		return reviewapi.SearchResult{}, err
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
	return out, nil
}
