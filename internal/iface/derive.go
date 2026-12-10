package iface

import (
	"cmp"
	"context"
	"slices"

	"github.com/jacoelho/rvw/internal/source"
)

// Request is what an extractor derives from: the changed files of its language and each side's
// tree.
type Request struct {
	Old, New Tree
	Files    []File
}

// File is one changed file by its path on each side; "" is a side it is absent on.
type File struct {
	OldPath, NewPath string
}

// Tree reads one side of the snapshot.
type Tree interface {
	// Exists reports whether the tree holds a file at path.
	Exists(ctx context.Context, path string) (bool, error)
	// Write writes the files under directory root ("" for the whole tree) into dir, keeping
	// their paths relative to the tree's root, and fails once more than limit bytes would be
	// written. It returns the bytes written.
	Write(ctx context.Context, root, dir string, limit int64) (int64, error)
}

// Site is a declaration's lines in the file at Path on one side, as an extractor reports them.
type Site struct {
	Path  string
	Lines source.LineRange
}

// Extracted is one derived interface change as an extractor reports it: Old and New are its
// declaration on each side it exists on, either nil when it lies outside the compared packages.
type Extracted struct {
	Old, New *Site
	Package  string
	Name     string
	Status   Status
	Impact   Impact
	Messages []string
}

// NotDerived is a package an extractor could not derive, and why (REQ-API-006).
type NotDerived struct {
	Package string
	Reason  string
}

// Derived is a derived interface change placed in the snapshot (Definitions: Derived interface
// change). Its ranges are the whole declaration; their marks cover the lines a quote shows.
type Derived struct {
	Old, New *Range
	Package  string
	Name     string
	Status   Status
	Impact   Impact
	Messages []string
}

// Placer finds a side's file in the snapshot: the changed file's index, or ok false for a file
// the change does not touch; and which of a changed file's lines the change removes or adds.
type Placer interface {
	ChangedFile(side source.Side, path string) (file int, ok bool)
	ChangedLines(ctx context.Context, file int, side source.Side, lines source.LineRange) ([]bool, error)
}

// Place turns extracted changes into derived ones, sorted by package and name, keeping at most
// MaxDerived, with marks on each range's first maxLines lines. Long messages are cut.
func Place(ctx context.Context, p Placer, extracted []Extracted, maxLines int) ([]Derived, error) {
	slices.SortStableFunc(extracted, func(a, b Extracted) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Name, b.Name))
	})
	extracted = extracted[:min(len(extracted), MaxDerived)]
	out := make([]Derived, 0, len(extracted))
	for _, e := range extracted {
		d := Derived{Package: e.Package, Name: e.Name, Status: e.Status, Impact: e.Impact, Messages: make([]string, len(e.Messages))}
		for k, m := range e.Messages {
			d.Messages[k] = cut(m, maxMessageBytes)
		}
		var err error
		if d.Old, err = place(ctx, p, source.SideOld, e.Old, maxLines); err != nil {
			return nil, err
		}
		if d.New, err = place(ctx, p, source.SideNew, e.New, maxLines); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func place(ctx context.Context, p Placer, side source.Side, s *Site, maxLines int) (*Range, error) {
	if s == nil {
		return nil, nil //nolint:nilnil // a side the change has no declaration on has no range
	}
	r := &Range{Path: s.Path, Lines: s.Lines}
	file, ok := p.ChangedFile(side, s.Path)
	if !ok {
		return r, nil
	}
	changed, err := p.ChangedLines(ctx, file, side, source.LineRange{Start: s.Lines.Start, End: min(s.Lines.End, s.Lines.Start+maxLines-1)})
	if err != nil {
		return nil, err
	}
	r.Marks = &Marks{File: file, Changed: changed}
	return r, nil
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !isRuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// Row is one row of the Interface changes view (REQ-NAV-019): a derived change with the agent
// entries whose range overlaps one of its ranges, or, with Derived nil, one agent entry that
// overlaps none. Agent holds indexes into the agent's entries.
type Row struct {
	Derived *Derived
	Agent   []int
}

// Join lists the derived changes in order, each with the agent entries overlapping it, then the
// agent entries that overlap none, in their order. An entry may overlap several derived changes.
func Join(derived []Derived, agent []Entry) []Row {
	rows := make([]Row, 0, len(derived)+len(agent))
	matched := make([]bool, len(agent))
	for k := range derived {
		row := Row{Derived: &derived[k]}
		for j, e := range agent {
			if overlaps(derived[k].Old, e.Old) || overlaps(derived[k].New, e.New) {
				row.Agent = append(row.Agent, j)
				matched[j] = true
			}
		}
		rows = append(rows, row)
	}
	for j := range agent {
		if !matched[j] {
			rows = append(rows, Row{Agent: []int{j}})
		}
	}
	return rows
}

func overlaps(a, b *Range) bool {
	return a != nil && b != nil && a.Marks != nil && b.Marks != nil && a.Marks.File == b.Marks.File &&
		a.Lines.Start <= b.Lines.End && b.Lines.Start <= a.Lines.End
}

// Disagrees reports whether the agent claims an impact and exactly one of it and the derived
// impact is breaking (REQ-NAV-019).
func Disagrees(agent, derived Impact) bool {
	return agent != ImpactNone && (agent == ImpactBreaking) != (derived == ImpactBreaking)
}
