package iface

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// State describes the coverage of an API comparison.
type State string

// StateRunning is the only nonterminal state.
const (
	StateNone        State = "none"
	StateRunning     State = "running"
	StateExcluded    State = "excluded"
	StateComplete    State = "complete"
	StatePartial     State = "partial"
	StateUnavailable State = "unavailable"
	StateFailed      State = "failed"
)

// Report is immutable after publication. Counts index the same slices used for paging and quoting.
type Report struct {
	State                                    State
	Scope, Error                             string
	Symbols, Diagnostics                     []Derived
	Unchecked                                []NotDerived
	Excluded                                 []string
	agent                                    []Entry
	bySymbol, byAgent                        []int
	Compared, Breaking, BreakingSymbols, All int
	omittedUnchecked, omittedExcluded        int
}

func initial(agent []Entry) *Report {
	return &Report{agent: agent, byAgent: make([]int, len(agent)), All: len(agent)}
}

// Pending exposes the placed seed before a result is available.
func Pending(agent []Entry, dirs []string) *Report {
	r := initial(agent)
	r.State = StateRunning
	if len(dirs) == 0 {
		r.State = StateNone
	}
	return r
}

// Count an upper bound for JSON punctuation, fixed keys, integers and any escaped text
// before allocating a page. A quote mark can expand to two bytes, a control byte to six.
func textSize(s string) int64 {
	var n int64 = 2
	for _, r := range s {
		switch {
		case r < 32:
			n += 6
		case r == '"' || r == '\\':
			n += 2
		default:
			n += int64(utf8.RuneLen(r))
		}
	}
	return n
}

func rowSize(d Derived) int64 {
	n := 256 + textSize(d.Package) + textSize(d.Name)
	for _, r := range []*Range{d.Old, d.New, d.OldCause, d.NewCause} {
		if r == nil {
			continue
		}
		n += 160 + textSize(r.Path)
		if r.Marks != nil {
			n += int64(len("[]") + len("false,")*len(r.Marks.Changed))
		}
	}
	for _, m := range d.Messages {
		n += 1 + textSize(m)
	}
	return n
}

func displayText(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	q := strconv.Quote(s)
	return q[1 : len(q)-1]
}

func summaryText(s string) string {
	s = displayText(s)
	if len(s) <= 500 {
		return s
	}
	n := 500
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func (c *collector) unchecked(n NotDerived) {
	if n.Subject == "" || strings.TrimSpace(n.Reason) == "" || (n.Scope != ScopePackage && n.Scope != ScopeDirectory) {
		c.err = fmt.Errorf("invalid unchecked scope %q for %q: expected a subject and reason", n.Scope, summaryText(n.Subject))
		return
	}
	n.Subject, n.Reason = displayText(n.Subject), displayText(n.Reason)
	size := scopeSize(n.Subject, n.Reason)
	if size > MaxRowBytes || size > c.left {
		c.report.omittedUnchecked++
		return
	}
	c.left -= size
	c.report.Unchecked = append(c.report.Unchecked, n)
}

func scopeSize(subject, reason string) int64 {
	return 192 + textSize(subject) + textSize(reason)
}

const reportLimit = "16 MiB report limit"

func (c *collector) finish(out Outcome) {
	r := c.report
	r.Scope = "Changed libraries only. Excludes tests, commands, vendored files and files outside the build. Manifest-only changes select no packages."
	if out.Scope != "" {
		r.Scope = summaryText(out.Scope) + " · " + r.Scope
	}
	if out.Overflow != "" {
		c.cutoff = NotDerived{Scope: ScopePackage, Subject: out.Overflow, Reason: reportLimit}
	}
	if c.cutoff.Subject != "" {
		// Charge the single cutoff to the summary reserve even when no row space remains.
		r.Unchecked = append(r.Unchecked, NotDerived{
			Scope: ScopePackage, Subject: summaryText(c.cutoff.Subject),
			Reason: fmt.Sprintf("%s reached. Omitted this and all subsequent packages (%d total).", c.cutoff.Reason, out.Remaining+1),
		})
	}
	for _, n := range out.Unchecked {
		c.unchecked(n)
	}
	for _, e := range out.Excluded {
		if strings.TrimSpace(e) == "" {
			c.err = errors.New("extractor excluded a directory without a reason")
			return
		}
		e = displayText(e)
		size := scopeSize("", e)
		if size > MaxRowBytes || size > c.left {
			r.omittedExcluded++
			continue
		}
		c.left -= size
		r.Excluded = append(r.Excluded, e)
	}
	r.omittedUnchecked += out.OmittedUnchecked
	r.omittedExcluded += out.OmittedExcluded
	if r.omittedUnchecked != 0 {
		r.Unchecked = append(r.Unchecked, NotDerived{Scope: ScopeSummary, Subject: "…", Reason: fmt.Sprintf("%d unchecked details omitted by report or page byte limits", r.omittedUnchecked)})
	}
	if r.omittedExcluded != 0 {
		r.Excluded = append(r.Excluded, fmt.Sprintf("%d exclusion details omitted by report or page byte limits", r.omittedExcluded))
	}
	switch {
	case len(r.Unchecked) > 0 && r.Compared > 0:
		r.State = StatePartial
	case len(r.Unchecked) > 0:
		r.State = StateUnavailable
	case r.Compared > 0:
		r.State = StateComplete
	case len(r.Excluded) > 0:
		r.State = StateExcluded
	default:
		r.State = StateFailed
		r.Error = "Go analysis returned no package outcomes"
	}
	r.bySymbol = make([]int, len(r.Symbols))
	r.All += len(r.Symbols) + len(r.Diagnostics)
	for i, d := range r.Symbols {
		if d.Verdict == VerdictBreaking {
			r.BreakingSymbols++
		}
		for j, e := range r.agent {
			if matches(d, e) {
				if r.byAgent[j] == 0 {
					r.All--
				}
				r.bySymbol[i]++
				r.byAgent[j]++
			}
		}
	}
	r.Breaking = r.BreakingSymbols
	for _, d := range r.Diagnostics {
		if d.Verdict == VerdictBreaking {
			r.Breaking++
		}
	}
}

func matches(d Derived, e Entry) bool { return overlaps(d.Old, e.Old) || overlaps(d.New, e.New) }

func overlaps(a, b *Range) bool {
	return a != nil && b != nil && a.Marks != nil && b.Marks != nil && a.Marks.File == b.Marks.File &&
		a.Lines.Start <= b.Lines.End && b.Lines.Start <= a.Lines.End
}

// Filter identifies a report list. Each list can contain several row kinds.
type Filter string

// Only All and Breaking can be narrowed by package.
const (
	FilterAll       Filter = "all"
	FilterBreaking  Filter = "breaking"
	FilterAgent     Filter = "agent"
	FilterUnchecked Filter = "unchecked"
	FilterExcluded  Filter = "excluded"
	FilterMatches   Filter = "matches"
)

// RowKind identifies the source list of an original index.
type RowKind string

// RowMatch and RowAgent both index the original seed order.
const (
	RowDerived    RowKind = "derived"
	RowDiagnostic RowKind = "diagnostic"
	RowAgent      RowKind = "agent"
	RowMatch      RowKind = "match"
	RowUnchecked  RowKind = "unchecked"
	RowExcluded   RowKind = "excluded"
)

// MaxPageRows bounds a page independently of its byte limit.
const MaxPageRows = 100

// Selection names a report list or the associations of one original symbol.
type Selection struct {
	Row           *int
	Filter        Filter
	Package       string
	Offset, Limit int
}

// Row refers to an original index in one report list.
type Row struct {
	Finding         *Derived
	Kind            RowKind
	Scope           ScopeKind
	Subject, Reason string
	Index, Matches  int
	Different       bool
}

// Page holds a contiguous slice of a filtered list.
type Page struct {
	Rows  []Row
	Total int
}

// AgentCount includes attached and unattached entries, each once.
func (r *Report) AgentCount() int { return len(r.agent) }

func (q Selection) validate(symbols int) error {
	if q.Limit < 1 || q.Limit > MaxPageRows || q.Offset < 0 {
		return fmt.Errorf("offset must be nonnegative and limit must be 1 to %d", MaxPageRows)
	}
	if q.Package != "" && q.Filter != FilterAll && q.Filter != FilterBreaking {
		return errors.New("package requires all or breaking")
	}
	if (q.Filter == FilterMatches) != (q.Row != nil) || q.Row != nil && (*q.Row < 0 || *q.Row >= symbols) {
		return errors.New("matches requires a valid symbol index")
	}
	return nil
}

// Page keeps only the requested window. Associations are resolved for one symbol at a time.
func (r *Report) Page(q Selection) (Page, error) {
	if err := q.validate(len(r.Symbols)); err != nil {
		return Page{}, err
	}
	var page Page
	left := MaxRowBytes
	full := false
	add := func(row Row) {
		page.Total++
		if full || page.Total <= q.Offset {
			return
		}
		n := scopeSize(row.Subject, row.Reason)
		if row.Finding != nil {
			n = rowSize(*row.Finding)
		}
		if n > left || len(page.Rows) == q.Limit {
			full = true
			return
		}
		left -= n
		page.Rows = append(page.Rows, row)
	}
	switch q.Filter {
	case FilterUnchecked:
		for i, v := range r.Unchecked {
			add(Row{Kind: RowUnchecked, Index: i, Scope: v.Scope, Subject: v.Subject, Reason: v.Reason})
		}
	case FilterExcluded:
		for i, v := range r.Excluded {
			add(Row{Kind: RowExcluded, Index: i, Reason: v})
		}
	case FilterMatches:
		d := r.Symbols[*q.Row]
		for i, e := range r.agent {
			if matches(d, e) {
				add(Row{Kind: RowMatch, Index: i, Matches: r.byAgent[i], Different: e.Impact != ImpactNone && (e.Impact == ImpactBreaking) != (d.Verdict == VerdictBreaking)})
			}
		}
	case FilterAgent:
		for i, n := range r.byAgent {
			add(Row{Kind: RowAgent, Index: i, Matches: n})
		}
	case FilterAll, FilterBreaking:
		for _, set := range []struct {
			kind     RowKind
			findings []Derived
			counts   []int
		}{
			{RowDerived, r.Symbols, r.bySymbol}, {RowDiagnostic, r.Diagnostics, nil},
		} {
			for i := range set.findings {
				d := &set.findings[i]
				if (q.Package != "" && q.Package != d.Package) || (q.Filter == FilterBreaking && d.Verdict != VerdictBreaking) {
					continue
				}
				row := Row{Kind: set.kind, Index: i, Finding: d}
				if set.counts != nil {
					row.Matches = set.counts[i]
				}
				add(row)
			}
		}
		if q.Filter == FilterAll && q.Package == "" {
			for i, n := range r.byAgent {
				if n == 0 {
					add(Row{Kind: RowAgent, Index: i})
				}
			}
		}
	default:
		return Page{}, fmt.Errorf("unknown report filter %q", q.Filter)
	}
	if q.Offset > page.Total {
		return Page{}, errors.New("offset exceeds result count")
	}
	return page, nil
}
