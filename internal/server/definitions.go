package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/symbols"
)

func sideNamed(v string) (source.Side, error) {
	switch reviewapi.Side(v) {
	case reviewapi.Old:
		return source.SideOld, nil
	case reviewapi.New:
		return source.SideNew, nil
	}
	return source.SideNew, fmt.Errorf(`%q is not "old" or "new"`, v)
}

// getDefinitions returns what the names on a line of file i mean. The line is one of the snapshot's side, not
// of the version reviewed before.
func (s *Server) getDefinitions(ctx context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.Definitions, error) {
	var i, line int
	var side source.Side
	if err := r.Parse(func(p *h.Params) {
		i, side, line = p.Query("i", g.fileIndex), p.Query("side", sideNamed), p.Query("line", lineNumber)
	}); err != nil {
		return reviewapi.Definitions{}, err
	}
	found := symbols.Asker{NoLanguageServers: s.cfg.NoLanguageServers}.Definitions(ctx, g.snap, i, side, line)
	if ended := ctx.Err(); ended != nil {
		return reviewapi.Definitions{}, ended
	}
	out := reviewapi.Definitions{Unavailable: found.Unavailable, Problem: found.Problem, Names: make([]reviewapi.Definition, len(found.Names))}
	for i, d := range found.Names {
		out.Names[i] = reviewapi.Definition{
			Name: d.Name, About: d.About, NoImplementations: d.NoImplementations,
			Definitions: placesOf(d.Definitions), Implementations: placesOf(d.Implementations), Omitted: d.Omitted,
		}
	}
	return out, nil
}

func placesOf(places []symbols.Place) []reviewapi.Place {
	out := make([]reviewapi.Place, len(places))
	for i, p := range places {
		out[i] = reviewapi.Place(p)
	}
	return out
}

// getCode returns a whole file of one side of the snapshot, changed or not.
func (s *Server) getCode(ctx context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.ContextLines, error) {
	var side source.Side
	var path string
	if err := r.Parse(func(p *h.Params) {
		side, path = p.Query("side", sideNamed), p.Query("path", h.String)
	}); err != nil {
		return reviewapi.ContextLines{}, err
	}
	data, err := g.snap.Tree(side).Read(ctx, path)
	switch {
	case errors.Is(err, source.ErrNoFile):
		return reviewapi.ContextLines{}, refuse(http.StatusNotFound, err.Error())
	case errors.Is(err, source.ErrLarge):
		return reviewapi.ContextLines{}, refuse(http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		return reviewapi.ContextLines{}, err
	}
	var spans [][]highlight.Span
	hl := highlighter{s: s, path: path, lang: language.Of(path)}
	if hl.enabled() {
		spans, err = hl.lines(ctx, data, nil)
	}
	out := reviewapi.ContextLines{Lines: []reviewapi.Line{}, Highlighted: hl.enabled() && err == nil}
	for text := range strings.Lines(validText(data)) {
		n := len(out.Lines) + 1
		out.Lines = append(out.Lines, reviewapi.Line{New: n, Text: strings.TrimSuffix(text, "\n"), Spans: spansAt(spans, n)})
	}
	return out, nil
}
