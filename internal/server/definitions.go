package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/lsp"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

// The bounds of a question about the names on a line (REQ-PERF-002).
const (
	maxNames           = 40
	maxImplementations = 200
	maxAbout           = 4 << 10
	// maxDiffering bounds the text sent to a language server because the worktree does not have it.
	maxDiffering      = 32 << 20
	maxDifferingFiles = 5000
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
	f := g.snap.File(i)
	path := f.NewPath
	if side == source.SideOld {
		path = f.OldPath
	}
	names, problem, err := s.definitions(r.Context(), g.snap, side, path, line)
	if ended := r.Context().Err(); ended != nil {
		s.fail(w, r, ended)
		return
	}
	out := reviewapi.Definitions{Names: names, Problem: problem}
	if err != nil {
		out.Unavailable = "Definitions are not available: " + err.Error() + "."
	}
	s.writeJSON(w, out)
}

func (s *Server) definitions(ctx context.Context, snap *source.Snapshot, side source.Side, path string, line int) (out []reviewapi.Definition, problem string, err error) {
	server, ok := lsp.For(language.Of(path))
	if !ok {
		return nil, "", errors.New("they are known only for Go, Rust and TypeScript files")
	}
	if s.cfg.NoLanguageServers {
		return nil, "", errors.New("they need a language server, and rvw was started with --no-lsp")
	}
	tree := snap.Tree(side)
	text, err := tree.Read(ctx, path)
	if err != nil {
		return nil, "", err
	}
	lines, err := highlighter{s: s, path: path, lang: language.Of(path)}.lines(ctx, text, func(n int) bool { return n == line })
	if err != nil {
		return nil, "", err
	}
	names, offsets := namesOn(language.Of(path), text, line, spansAt(lines, line))
	if len(names) == 0 {
		return nil, "", errors.New("the line has no names")
	}
	differing, err := snap.WorktreeDiffers(ctx, side, func(p string) bool { return p != path && server.Reads(p) }, maxDiffering)
	if err != nil {
		return nil, "", err
	}
	if len(differing) > maxDifferingFiles {
		return nil, "", fmt.Errorf("%d files differ from the worktree, more than %d", len(differing), maxDifferingFiles)
	}
	documents := make([]lsp.Document, len(differing))
	for i, d := range differing {
		documents[i] = lsp.Document(d)
	}
	found, problem, err := server.Names(ctx, snap.TopLevel(), documents, lsp.Document{Path: path, Text: text}, offsets)
	if err != nil {
		return nil, "", err
	}
	reviewed, err := reviewedPaths(ctx, tree, found)
	if err != nil {
		return nil, "", err
	}
	for i, n := range found {
		if n.About == "" && highlight.Contextual(language.Of(path), names[i]) {
			continue // a keyword here: the server only names the declaration around it
		}
		d := reviewapi.Definition{
			Name: names[i], About: cutText(n.About, maxAbout), NoImplementations: n.Refusal,
			Definitions: placesIn(reviewed, n.Definitions),
		}
		d.Implementations = slices.DeleteFunc(placesIn(reviewed, n.Implementations), func(p reviewapi.Place) bool {
			return slices.Contains(d.Definitions, p)
		})
		if more := len(d.Implementations) - maxImplementations; more > 0 {
			d.Implementations, d.Omitted = d.Implementations[:maxImplementations], more
		}
		same := func(other reviewapi.Definition) bool {
			if len(d.Definitions) > 0 {
				return other.Name == d.Name && slices.Equal(other.Definitions, d.Definitions)
			}
			return reflect.DeepEqual(d, other)
		}
		if (d.About != "" || len(d.Definitions) > 0) && !slices.ContainsFunc(out, same) {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, "", errors.New(server.Name() + " knows none of the names on this line")
	}
	return out, problem, nil
}

// namesOn returns the first names in the code of a line and their byte offsets in the file.
func namesOn(lang language.ID, text []byte, line int, spans []highlight.Span) (names []string, offsets []int) {
	at := 0
	for range line - 1 {
		at += bytes.IndexByte(text[at:], '\n') + 1
	}
	inName := func(r rune) bool {
		return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
	}
	for _, span := range spans {
		start := at
		at += len(span.Text)
		switch span.Class {
		case highlight.ClassKeyword:
			if !highlight.Contextual(lang, span.Text) {
				continue
			}
		case highlight.ClassString, highlight.ClassComment, highlight.ClassNumber, highlight.ClassOperator:
			continue
		case highlight.ClassPlain, highlight.ClassFunction, highlight.ClassType:
		}
		for rest := span.Text; ; {
			from := strings.IndexFunc(rest, inName)
			if from < 0 || len(names) == maxNames {
				break
			}
			name := rest[from:]
			if end := strings.IndexFunc(name, func(r rune) bool { return !inName(r) }); end >= 0 {
				name = name[:end]
			}
			if name != "_" {
				names, offsets = append(names, name), append(offsets, start+len(span.Text)-len(rest)+from)
			}
			rest = rest[from+len(name):]
		}
	}
	return names, offsets
}

// reviewedPaths returns which of the files that a server named are in the tree.
func reviewedPaths(ctx context.Context, tree source.Tree, found []lsp.Name) (map[string]bool, error) {
	named := map[string]bool{}
	for _, n := range found {
		for _, p := range slices.Concat(n.Definitions, n.Implementations) {
			named[p.Path] = true
		}
	}
	files, err := tree.RegularFiles(ctx, func(p string) bool { return named[p] })
	if err != nil {
		return nil, err
	}
	in := make(map[string]bool, len(files))
	for _, f := range files {
		in[f.Path] = true
	}
	return in, nil
}

func placesIn(reviewed map[string]bool, places []lsp.Place) []reviewapi.Place {
	out := []reviewapi.Place{}
	for _, p := range places {
		if reviewed[p.Path] {
			out = append(out, reviewapi.Place(p))
		}
	}
	return out
}

func cutText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "") + "…"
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
