// Package declarations compares physical Go declaration spans within one file pair.
package declarations

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strings"
	"sync"
)

// Span is an inclusive physical line range. Its zero value means absent.
type Span struct{ Start, End int }

// Location identifies a declaration's parts on one side of the file.
type Location struct{ Header, Body, Doc Span }

// Change is a source edit, or an unpaired location when only one side is set.
type Change struct {
	Old, New          *Location
	Name              string
	Header, Body, Doc bool
}

// MaxChanges is the most entries an Outline retains.
const MaxChanges = 500

// Outline retains at most MaxChanges entries, in source order.
type Outline struct {
	Changes []Change
	Omitted int
}

type part struct {
	text  []byte
	lines Span
}

type symbol struct {
	names             []string
	header, body, doc part
	kind              token.Token
}

func (s *symbol) name() string { return strings.Join(s.names, ", ") }

func (s *symbol) location() *Location {
	return &Location{Header: s.header.lines, Body: s.body.lines, Doc: s.doc.lines}
}

type sourceText struct {
	header, body, doc string
	kind              token.Token
}

func (s *symbol) text() sourceText {
	return sourceText{string(s.header.text), string(s.body.text), string(s.doc.text), s.kind}
}

type file struct {
	byName  map[string]int
	pkg     string
	symbols []symbol
}

func (f *file) add(s symbol) {
	index := len(f.symbols)
	f.symbols = append(f.symbols, s)
	for _, name := range s.names {
		if _, exists := f.byName[name]; exists || name == "_" || strings.HasSuffix(name, "._") {
			f.byName[name] = -1
		} else {
			f.byName[name] = index
		}
	}
}

func (f *file) match(i int, other file) *symbol {
	names := f.symbols[i].names
	j, ok := other.byName[names[0]]
	if !ok || j < 0 || f.pkg != other.pkg || !slices.Equal(names, other.symbols[j].names) {
		return nil
	}
	for _, name := range names {
		if f.byName[name] != i || other.byName[name] != j {
			return nil
		}
	}
	return &other.symbols[j]
}

// Cancel exact copies by multiplicity before reporting unpaired locations. Source order
// selects a representative of indistinguishable copies, never a partner for an edit.
func unchangedCopies(before, after file) map[*symbol]bool {
	if before.pkg != after.pkg {
		return nil
	}
	ambiguous := func(s *symbol) bool {
		for _, name := range s.names {
			if before.byName[name] < 0 || after.byName[name] < 0 {
				return true
			}
		}
		return false
	}
	copies := make(map[sourceText][]*symbol)
	for i := range before.symbols {
		s := &before.symbols[i]
		if ambiguous(s) {
			key := s.text()
			copies[key] = append(copies[key], s)
		}
	}
	unchanged := make(map[*symbol]bool)
	for i := range after.symbols {
		s := &after.symbols[i]
		if !ambiguous(s) {
			continue
		}
		key := s.text()
		if old := copies[key]; len(old) > 0 {
			unchanged[old[0]], unchanged[s] = true, true
			copies[key] = old[1:]
		}
	}
	return unchanged
}

// Compare parses each present side once. Only a nil slice means the file is absent.
func Compare(ctx context.Context, old, head []byte) (Outline, error) {
	if err := ctx.Err(); err != nil {
		return Outline{}, err
	}
	var before, after file
	var oldErr, newErr error
	var parsing sync.WaitGroup
	if old != nil {
		parsing.Go(func() { before, oldErr = parse(old) })
	}
	if head != nil && ctx.Err() == nil {
		after, newErr = parse(head)
	}
	parsing.Wait()
	if err := ctx.Err(); err != nil {
		return Outline{}, err
	}
	if oldErr != nil {
		return Outline{}, fmt.Errorf("old side: %w", oldErr)
	}
	if newErr != nil {
		return Outline{}, fmt.Errorf("new side: %w", newErr)
	}
	return compare(before, after), nil
}

// Unpaired old locations merge by physical line with the new file's declarations.
func compare(before, after file) Outline {
	var out Outline
	unchanged := unchangedCopies(before, after)
	for i, j := 0, 0; i < len(before.symbols) || j < len(after.symbols); {
		var change Change
		if j == len(after.symbols) || i < len(before.symbols) && before.symbols[i].header.lines.Start <= after.symbols[j].header.lines.Start {
			s := &before.symbols[i]
			if !unchanged[s] && before.match(i, after) == nil {
				change = Change{Name: s.name(), Old: s.location()}
			}
			i++
		} else {
			s := &after.symbols[j]
			if !unchanged[s] {
				change = difference(after.match(j, before), s)
			}
			j++
		}
		if change.Name == "" {
			continue
		}
		if len(out.Changes) == MaxChanges {
			out.Omitted++
			continue
		}
		out.Changes = append(out.Changes, change)
	}
	return out
}

func difference(old, head *symbol) Change {
	if old == nil {
		return Change{Name: head.name(), New: head.location()}
	}
	header := old.kind != head.kind || !bytes.Equal(old.header.text, head.header.text)
	body := !bytes.Equal(old.body.text, head.body.text)
	doc := !bytes.Equal(old.doc.text, head.doc.text)
	if !header && !body && !doc {
		return Change{}
	}
	return Change{Name: head.name(), Old: old.location(), New: head.location(), Header: header, Body: body, Doc: doc}
}

type source struct {
	file *token.File
	data []byte
}

func (s source) part(start, end token.Pos) part {
	line := func(pos token.Pos) int { return s.file.PositionFor(pos, false).Line }
	return part{text: s.data[s.file.Offset(start):s.file.Offset(end)], lines: Span{line(start), line(end - 1)}}
}

func (s source) docs(doc *ast.CommentGroup) part {
	if doc == nil {
		return part{}
	}
	// ast.Comment.End uses the length after CR stripping. Locate the physical end.
	last := doc.List[len(doc.List)-1].Pos()
	rest := s.data[s.file.Offset(last):]
	n := bytes.IndexByte(rest, '\n')
	if n < 0 {
		n = len(rest)
	}
	if rest[1] == '*' {
		n = bytes.Index(rest[2:], []byte("*/")) + 4
	}
	return s.part(doc.Pos(), last+token.Pos(n))
}

func parse(data []byte) (file, error) {
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, "", data, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		if list, ok := errors.AsType[scanner.ErrorList](err); ok && len(list) > 0 {
			first := list[0]
			line := 1 + bytes.Count(data[:first.Pos.Offset], []byte{'\n'})
			return file{}, fmt.Errorf("line %d: %.200s", line, first.Msg)
		}
		return file{}, err
	}
	src := source{data: data, file: fset.File(tree.Pos())}
	out := file{pkg: tree.Name.Name, byName: make(map[string]int, len(tree.Decls)), symbols: make([]symbol, 0, len(tree.Decls))}
	for _, d := range tree.Decls {
		switch decl := d.(type) {
		case *ast.FuncDecl:
			fn, err := src.function(decl)
			if err != nil {
				return file{}, err
			}
			out.add(fn)
		case *ast.GenDecl:
			src.specs(decl, &out)
		}
	}
	return out, nil
}

func (s source) function(d *ast.FuncDecl) (symbol, error) {
	fn := symbol{names: []string{d.Name.Name}, kind: token.FUNC, doc: s.docs(d.Doc)}
	if d.Recv != nil {
		base := receiver(d.Recv)
		if base == "" {
			return symbol{}, fmt.Errorf("line %d: unsupported receiver", s.file.PositionFor(d.Pos(), false).Line)
		}
		fn.names[0] = base + "." + d.Name.Name
	}
	end := d.End()
	if d.Body != nil {
		fn.body = s.part(d.Body.Pos(), d.Body.End())
		end = d.Body.Pos()
	}
	fn.header = s.part(d.Pos(), end)
	return fn, nil
}

func receiver(recv *ast.FieldList) string {
	if len(recv.List) != 1 || len(recv.List[0].Names) > 1 {
		return ""
	}
	base := ast.Unparen(recv.List[0].Type)
	if p, ok := base.(*ast.StarExpr); ok {
		base = ast.Unparen(p.X)
	}
	switch x := base.(type) {
	case *ast.IndexExpr:
		base = ast.Unparen(x.X)
	case *ast.IndexListExpr:
		base = ast.Unparen(x.X)
	}
	if id, ok := base.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func (s source) specs(d *ast.GenDecl, out *file) {
	for i, spec := range d.Specs {
		var names []string
		var doc *ast.CommentGroup
		switch x := spec.(type) {
		case *ast.TypeSpec:
			names, doc = []string{x.Name.Name}, x.Doc
		case *ast.ValueSpec:
			names = make([]string, len(x.Names))
			for j, id := range x.Names {
				names[j] = id.Name
			}
			doc = x.Doc
		default:
			continue
		}
		start := spec.Pos()
		if !d.Lparen.IsValid() {
			start = d.Pos()
		}
		if i == 0 && doc == nil {
			doc = d.Doc
		}
		out.add(symbol{names: names, kind: d.Tok, header: s.part(start, spec.End()), doc: s.docs(doc)})
	}
}
