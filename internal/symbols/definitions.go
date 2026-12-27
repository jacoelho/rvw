package symbols

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/lsp"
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

// Place is a line of a file of the snapshot, which need not be a changed one.
type Place struct {
	Path string
	Line int
}

// Definition is what a language server says of one name.
type Definition struct {
	Name              string
	About             string // the declaration and its documentation, as plain text
	NoImplementations string // the server's reason for giving none
	Definitions       []Place
	Implementations   []Place // without the definitions; for a concrete Go type or method, the interfaces that it implements
	Omitted           int     // implementations left out of a long list
}

// Definitions says what the names on a line mean, or why that is not known.
type Definitions struct {
	Unavailable string
	Problem     string // what kept the server from loading the whole project, so that places may be missing
	Names       []Definition
}

// Definitions returns what the names on a line of one side of the snapshot's file i mean. Its places are only
// those in the files of that side.
func (a Asker) Definitions(ctx context.Context, snap *source.Snapshot, i int, side source.Side, line int) Definitions {
	f := snap.File(i)
	path := f.NewPath
	if side == source.SideOld {
		path = f.OldPath
	}
	names, problem, err := a.definitions(ctx, snap, side, path, line)
	if err != nil {
		return Definitions{Unavailable: "Definitions are not available: " + err.Error() + "."}
	}
	return Definitions{Names: names, Problem: problem}
}

func (a Asker) definitions(ctx context.Context, snap *source.Snapshot, side source.Side, path string, line int) (out []Definition, problem string, err error) {
	server, ok := lsp.For(language.Of(path))
	if !ok {
		return nil, "", errors.New("they are known only for Go, Rust and TypeScript files")
	}
	if a.NoLanguageServers {
		return nil, "", errors.New("they need a language server, and rvw was started with --no-lsp")
	}
	tree := snap.Tree(side)
	text, err := tree.Read(ctx, path)
	if err != nil {
		return nil, "", err
	}
	spans, err := spansOn(ctx, language.Of(path), text, line)
	if err != nil {
		return nil, "", err
	}
	names, offsets := namesOn(language.Of(path), text, line, spans)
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
		d := Definition{
			Name: names[i], About: cutText(n.About, maxAbout), NoImplementations: n.Refusal,
			Definitions: placesIn(reviewed, n.Definitions),
		}
		d.Implementations = slices.DeleteFunc(placesIn(reviewed, n.Implementations), func(p Place) bool {
			return slices.Contains(d.Definitions, p)
		})
		if more := len(d.Implementations) - maxImplementations; more > 0 {
			d.Implementations, d.Omitted = d.Implementations[:maxImplementations], more
		}
		same := func(other Definition) bool {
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

// spansOn returns the highlight spans of one line, or none for a line after the end.
func spansOn(ctx context.Context, lang language.ID, text []byte, line int) ([]highlight.Span, error) {
	ctx, cancel := context.WithTimeout(ctx, highlight.Budget)
	defer cancel()
	lines, err := highlight.Lines(ctx, lang, strings.ToValidUTF8(string(text), string(utf8.RuneError)), func(n int) bool { return n == line })
	if err != nil || line > len(lines) {
		return nil, err
	}
	return lines[line-1], nil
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

func placesIn(reviewed map[string]bool, places []lsp.Place) []Place {
	out := []Place{}
	for _, p := range places {
		if reviewed[p.Path] {
			out = append(out, Place(p))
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
