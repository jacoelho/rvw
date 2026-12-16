package iface

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jacoelho/rvw/internal/source"
)

// MaxTreeBytes bounds materialisation on one side.
const MaxTreeBytes int64 = 2 << 30
const timeout = 120 * time.Second

// Extractor prepares candidates without I/O and emits complete packages in import path order.
type Extractor interface {
	Candidates(files []File) []string
	Extract(ctx context.Context, req Request) (Outcome, error)
}

// Request grants one run access to immutable trees. Emit returns false to stop comparison.
type Request struct {
	Old, New Tree
	Emit     func(pkg string, rows []Extracted) bool
	Dirs     []string
	Limit    int64
}

// Outcome describes the scope outside the successfully compared packages.
type Outcome struct {
	Scope     string
	Overflow  string // first package too large to send to Emit
	Unchecked []NotDerived
	Excluded  []string
	Remaining int // packages after a cutoff in the extractor or Emit
	// Details the extractor left out under the byte limits.
	OmittedUnchecked, OmittedExcluded int
}

// File names the snapshot paths on each side.
type File struct{ OldPath, NewPath string }

// Tree reads one side of a snapshot.
type Tree interface {
	Exists(ctx context.Context, path string) (bool, error)
	Files(ctx context.Context, dir string) ([]string, error)
	Write(ctx context.Context, root, dir string, limit int64) (int64, error)
}

// Site is a physical declaration extent.
type Site struct {
	Path  string
	Lines source.LineRange
}

// Verdict is apidiff's compatibility assessment.
type Verdict string

// Compatibility verdicts.
const (
	VerdictBreaking   Verdict = "breaking"
	VerdictCompatible Verdict = "compatible"
)

// Extracted holds a symbol change or, when Name is empty, a package diagnostic.
type Extracted struct {
	Old, New, OldCause, NewCause *Site
	Package, Name                string
	Status                       Status
	Verdict                      Verdict
	Messages                     []string
}

// ScopeKind distinguishes a snapshot directory from a package import path.
type ScopeKind string

// ScopeSummary identifies a truncation notice.
const (
	ScopeDirectory ScopeKind = "directory"
	ScopePackage   ScopeKind = "package"
	ScopeSummary   ScopeKind = "summary"
)

// NotDerived identifies unchecked work.
type NotDerived struct {
	Scope           ScopeKind
	Subject, Reason string
}

// Derived holds snapshot placements for an affected symbol and its independently proven cause.
type Derived struct {
	Old, New, OldCause, NewCause *Range
	Package, Name                string
	Status                       Status
	Verdict                      Verdict
	Messages                     []string
}

// Placer returns changed-file marks, or nil for an unchanged file.
type Placer interface {
	Marks(ctx context.Context, side source.Side, path string, lines source.LineRange) (*Marks, error)
}

// Candidates is the sole scheduling and timeout input for one snapshot.
func Candidates(x Extractor, snap *source.Snapshot) []string {
	if x == nil {
		return nil
	}
	files := make([]File, 0, snap.FileCount())
	for i := range snap.FileCount() {
		if snap.VendoredDir(i) == "" {
			f := snap.File(i)
			files = append(files, File{OldPath: f.OldPath, NewPath: f.NewPath})
		}
	}
	return x.Candidates(files)
}

func place(ctx context.Context, p Placer, e Extracted) (Derived, error) {
	d := Derived{Package: e.Package, Name: e.Name, Status: e.Status, Verdict: e.Verdict, Messages: e.Messages}
	for _, v := range []struct {
		site *Site
		dst  **Range
		side source.Side
	}{
		{e.Old, &d.Old, source.SideOld}, {e.New, &d.New, source.SideNew},
		{e.OldCause, &d.OldCause, source.SideOld}, {e.NewCause, &d.NewCause, source.SideNew},
	} {
		if s := v.site; s != nil {
			marks, err := p.Marks(ctx, v.side, s.Path, s.Lines)
			if err != nil {
				return Derived{}, fmt.Errorf("place %s.%s at %s: %w", e.Package, e.Name, s.Path, err)
			}
			*v.dst = &Range{Path: s.Path, Lines: s.Lines, Marks: marks}
		}
	}
	return d, nil
}

// Derive publishes only whole packages, with no provisional results on timeout or failure.
func Derive(ctx context.Context, x Extractor, req Request, p Placer, agent []Entry) *Report {
	run, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c := newCollector(agent)
	req.Limit = MaxTreeBytes
	req.Emit = func(pkg string, rows []Extracted) bool {
		return c.accept(run, p, pkg, rows)
	}
	out, err := x.Extract(run, req)
	err = errors.Join(err, c.err, run.Err())
	if err == nil {
		c.finish(out)
		err = errors.Join(c.err, run.Err())
	}
	deadline, _ := run.Deadline()
	switch {
	case errors.Is(err, context.DeadlineExceeded) || !time.Now().Before(deadline):
		late := newCollector(agent)
		for _, dir := range req.Dirs {
			late.unchecked(NotDerived{Scope: ScopeDirectory, Subject: dir, Reason: fmt.Sprintf("derivation did not finish within %v", timeout)})
		}
		late.finish(Outcome{})
		return late.report
	case err != nil:
		r := initial(agent)
		r.State = StateFailed
		r.Error = summaryText("derive Go interface changes: " + err.Error())
		return r
	default:
		return c.report
	}
}

func newCollector(agent []Entry) collector {
	return collector{report: initial(agent), left: MaxReportBytes - 4096 - 128*int64(len(agent))}
}

type collector struct {
	report *Report
	err    error
	cutoff NotDerived
	left   int64
}

func (c *collector) accept(ctx context.Context, p Placer, pkg string, rows []Extracted) bool {
	if ctx.Err() != nil || c.err != nil {
		return false
	}
	if pkg == "" {
		c.err = errors.New("extractor emitted a package without an import path")
		return false
	}
	r := c.report
	if len(rows) > MaxDerived-len(r.Symbols)-len(r.Diagnostics) {
		c.cutoff = NotDerived{Scope: ScopePackage, Subject: pkg, Reason: fmt.Sprintf("%d change limit", MaxDerived)}
		return false
	}
	slices.SortStableFunc(rows, func(a, b Extracted) int { return cmp.Compare(a.Name, b.Name) })
	staged := make([]Derived, 0, len(rows))
	var size int64
	for _, e := range rows {
		if ctx.Err() != nil {
			return false
		}
		e.Package = pkg
		d, err := place(ctx, p, e)
		if err != nil {
			c.err = err
			return false
		}
		n := rowSize(d)
		if n > MaxRowBytes {
			c.unchecked(NotDerived{Scope: ScopePackage, Subject: pkg, Reason: "a finding exceeds the 256 KiB page limit"})
			return true
		}
		size += n
		if size > c.left {
			c.cutoff = NotDerived{Scope: ScopePackage, Subject: pkg, Reason: reportLimit}
			return false
		}
		staged = append(staged, d)
	}
	c.left -= size
	for _, d := range staged {
		if d.Name == "" {
			r.Diagnostics = append(r.Diagnostics, d)
		} else {
			r.Symbols = append(r.Symbols, d)
		}
	}
	r.Compared++
	return true
}
