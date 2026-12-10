package iface

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/source"
)

// MaxTreeBytes bounds the bytes an extractor writes for one side (REQ-API-005).
const MaxTreeBytes = 2 << 30

// timeout bounds one derivation (REQ-API-005).
const timeout = 120 * time.Second

// Extractor derives one language's interface changes from the two sides of a change
// (REQ-API-001 to REQ-API-006).
type Extractor interface {
	// Language is the language of the files the extractor derives.
	Language() language.ID
	// Packages names what the extractor derives files in, by the name a NotDerived gives it.
	// Derivation names them all as not derived when it runs out of time.
	Packages(files []File) []string
	// Extract returns the changes, and the packages it could not derive with why; an error is a
	// failure to read the trees or an ended ctx. Extract leaves nothing behind when it returns.
	Extract(ctx context.Context, req Request) ([]Extracted, []NotDerived, error)
}

// Extractors is a set of extractors, at most one per language. The zero value has none.
type Extractors struct {
	list []Extractor // sorted by language
}

// NewExtractors returns the set of xs; two extractors of one language are an error.
func NewExtractors(xs ...Extractor) (Extractors, error) {
	list := slices.SortedFunc(slices.Values(xs), func(a, b Extractor) int { return cmp.Compare(a.Language(), b.Language()) })
	for k := 1; k < len(list); k++ {
		if list[k].Language() == list[k-1].Language() {
			return Extractors{}, fmt.Errorf("two extractors of %s", list[k].Language())
		}
	}
	return Extractors{list: list}, nil
}

// Eligible returns the changed files of snap each extractor derives: those whose old or new path
// is in its language, vendored files left out (REQ-API-001).
func (x Extractors) Eligible(snap *source.Snapshot) Eligible {
	files := make([][]File, len(x.list))
	for i := range snap.FileCount() {
		if snap.VendoredDir(i) != "" {
			continue
		}
		f := snap.File(i)
		old, nw := language.Of(f.OldPath), language.Of(f.NewPath)
		for k, e := range x.list {
			if l := e.Language(); l == old || l == nw {
				files[k] = append(files[k], File{OldPath: f.OldPath, NewPath: f.NewPath})
			}
		}
	}
	var e Eligible
	for k, fs := range files {
		if len(fs) > 0 {
			e.groups = append(e.groups, group{x: x.list[k], files: fs})
		}
	}
	return e
}

// Eligible is the changed files of a snapshot each extractor derives. The zero value has none.
type Eligible struct {
	groups []group // by extractor language
}

type group struct {
	x     Extractor
	files []File
}

// Empty reports whether no extractor has a file to derive (REQ-NAV-019).
func (e Eligible) Empty() bool { return len(e.groups) == 0 }

// Derive runs each extractor, in language order, on its files of the trees old and new, and
// places the changes with p (REQ-API-001 to REQ-API-006). Derivation is all or nothing: an
// extractor's error fails it, and when it runs out of time (REQ-API-005) it derives no change
// and names every package of the eligible files as not derived. When ctx ends first, it returns
// ctx's error.
func (e Eligible) Derive(ctx context.Context, old, nw Tree, p Placer) ([]Derived, []NotDerived, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req := Request{Old: old, New: nw, Limit: MaxTreeBytes}
	var extracted []Extracted
	var not []NotDerived
	for _, g := range e.groups {
		req.Files = g.files
		x, n, err := g.x.Extract(runCtx, req)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, nil, ctxErr
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, e.timedOut(), nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("derive %s interface changes: %w", g.x.Language(), err)
		}
		extracted, not = append(extracted, x...), append(not, n...)
	}
	derived, over, err := Place(runCtx, p, extracted)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, nil, ctxErr
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, e.timedOut(), nil
	}
	return derived, append(not, over...), err
}

// timedOut names every package of the eligible files as not derived for REQ-API-005's time limit.
func (e Eligible) timedOut() []NotDerived {
	pkgs := map[string]bool{}
	for _, g := range e.groups {
		for _, p := range g.x.Packages(g.files) {
			pkgs[p] = true
		}
	}
	reason := fmt.Sprintf("derivation did not finish within %v", timeout)
	out := make([]NotDerived, 0, len(pkgs))
	for _, p := range slices.Sorted(maps.Keys(pkgs)) {
		out = append(out, NotDerived{Package: p, Reason: reason})
	}
	return out
}

// Request is what an extractor derives from: the changed files of its language, each side's
// tree, and the most bytes it may write for one side.
type Request struct {
	Old, New Tree
	Files    []File
	Limit    int64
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

// Placer places a derived range in the snapshot.
type Placer interface {
	// Marks returns the marks of lines in the file at path on side, or nil when the change does
	// not touch that file. The marks cover the lines a quote of the range shows.
	Marks(ctx context.Context, side source.Side, path string, lines source.LineRange) (*Marks, error)
}

// Place turns extracted changes into derived ones, sorted by package and name, with each range
// marked by p. Long messages are cut. Past MaxDerived changes it keeps the packages whose changes
// fit, in package order, and names the rest as not derived (REQ-API-006). It is Derive's last step.
func Place(ctx context.Context, p Placer, extracted []Extracted) ([]Derived, []NotDerived, error) {
	slices.SortStableFunc(extracted, func(a, b Extracted) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Name, b.Name))
	})
	extracted, over := keepPackages(extracted)
	out := make([]Derived, 0, len(extracted))
	for _, e := range extracted {
		d := Derived{Package: e.Package, Name: e.Name, Status: e.Status, Impact: e.Impact, Messages: make([]string, len(e.Messages))}
		for k, m := range e.Messages {
			d.Messages[k] = cut(m, maxMessageBytes)
		}
		var err error
		if d.Old, err = place(ctx, p, source.SideOld, e.Old); err != nil {
			return nil, nil, err
		}
		if d.New, err = place(ctx, p, source.SideNew, e.New); err != nil {
			return nil, nil, err
		}
		out = append(out, d)
	}
	return out, over, nil
}

// keepPackages returns the changes of the first packages of sorted whose changes total at most
// MaxDerived, and the packages after them as not derived for that limit.
func keepPackages(sorted []Extracted) ([]Extracted, []NotDerived) {
	if len(sorted) <= MaxDerived {
		return sorted, nil
	}
	cut := MaxDerived
	for cut > 0 && sorted[cut-1].Package == sorted[cut].Package {
		cut--
	}
	reason := fmt.Sprintf("the change has more than %d derived interface changes", MaxDerived)
	var over []NotDerived
	for k := cut; k < len(sorted); k++ {
		if k == cut || sorted[k].Package != sorted[k-1].Package {
			over = append(over, NotDerived{Package: sorted[k].Package, Reason: reason})
		}
	}
	return sorted[:cut], over
}

func place(ctx context.Context, p Placer, side source.Side, s *Site) (*Range, error) {
	if s == nil {
		return nil, nil //nolint:nilnil // a side the change has no declaration on has no range
	}
	marks, err := p.Marks(ctx, side, s.Path, s.Lines)
	if err != nil {
		return nil, err
	}
	return &Range{Path: s.Path, Lines: s.Lines, Marks: marks}, nil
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
