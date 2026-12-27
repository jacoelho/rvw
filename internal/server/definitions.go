package server

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/symbols"
)

func sideParam(w http.ResponseWriter, q url.Values) (side source.Side, ok bool) {
	switch reviewapi.Side(q.Get("side")) {
	case reviewapi.Old:
		return source.SideOld, true
	case reviewapi.New:
		return source.SideNew, true
	}
	http.Error(w, `side must be "old" or "new"`, http.StatusBadRequest)
	return source.SideNew, false
}

// getDefinitions returns what the names on a line of file i mean. The line is one of the snapshot's side, not
// of the version reviewed before.
func (s *Server) getDefinitions(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	i, ok := g.fileIndex(w, q.Get("i"))
	if !ok {
		return
	}
	side, ok := sideParam(w, q)
	if !ok {
		return
	}
	line, err := strconv.Atoi(q.Get("line"))
	if err != nil || line < 1 {
		http.Error(w, "line must be a positive number", http.StatusBadRequest)
		return
	}
	found := symbols.Asker{NoLanguageServers: s.cfg.NoLanguageServers}.Definitions(r.Context(), g.snap, i, side, line)
	if ended := r.Context().Err(); ended != nil {
		s.fail(w, r, ended)
		return
	}
	out := reviewapi.Definitions{Unavailable: found.Unavailable, Problem: found.Problem, Names: make([]reviewapi.Definition, len(found.Names))}
	for i, d := range found.Names {
		out.Names[i] = reviewapi.Definition{
			Name: d.Name, About: d.About, NoImplementations: d.NoImplementations,
			Definitions: placesOf(d.Definitions), Implementations: placesOf(d.Implementations), Omitted: d.Omitted,
		}
	}
	s.writeJSON(w, out)
}

func placesOf(places []symbols.Place) []reviewapi.Place {
	out := make([]reviewapi.Place, len(places))
	for i, p := range places {
		out[i] = reviewapi.Place(p)
	}
	return out
}

// getCode returns a whole file of one side of the snapshot, changed or not.
func (s *Server) getCode(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	side, ok := sideParam(w, q)
	if !ok {
		return
	}
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	path := q.Get("path")
	data, err := g.snap.Tree(side).Read(r.Context(), path)
	switch {
	case errors.Is(err, source.ErrNoFile):
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	case errors.Is(err, source.ErrLarge):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}
	var spans [][]highlight.Span
	h := highlighter{s: s, path: path, lang: language.Of(path)}
	if h.enabled() {
		spans, err = h.lines(r.Context(), data, nil)
	}
	out := reviewapi.ContextLines{Lines: []reviewapi.Line{}, Highlighted: h.enabled() && err == nil}
	for text := range strings.Lines(validText(data)) {
		n := len(out.Lines) + 1
		out.Lines = append(out.Lines, reviewapi.Line{New: n, Text: strings.TrimSuffix(text, "\n"), Spans: spansAt(spans, n)})
	}
	s.writeJSON(w, out)
}
