package review

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

// seedInterface is an interface change as the seed names it, before the snapshot places its ranges.
type seedInterface struct {
	old, new *Target
	name     string
	note     string
	impact   iface.Impact
}

// interfaceEntry is one interface change of the document: a well-formed one or why it is not.
type interfaceEntry struct {
	problem string
	change  seedInterface
}

type seedSpanJSON struct {
	Path  *string `json:"path"`
	Start int     `json:"start"`
	End   int     `json:"end"`
}

func parseSeedInterface(raw jsontext.Value) (seedInterface, error) {
	var w struct {
		Name   *string       `json:"name"`
		Note   *string       `json:"note"`
		Impact *string       `json:"impact"`
		Old    *seedSpanJSON `json:"old"`
		New    *seedSpanJSON `json:"new"`
	}
	if err := decodeStrict(raw, &w); err != nil {
		return seedInterface{}, err
	}
	if w.Name == nil {
		return seedInterface{}, invalid("missing name")
	}
	if err := iface.CheckName(*w.Name); err != nil {
		return seedInterface{}, invalid("%v", err)
	}
	c := seedInterface{name: *w.Name}
	if w.Note != nil {
		if err := checkStepText("note", *w.Note); err != nil {
			return seedInterface{}, err
		}
		c.note = *w.Note
	}
	if w.Impact != nil {
		i, err := iface.ParseImpact(*w.Impact)
		if err != nil {
			return seedInterface{}, invalid("%v", err)
		}
		c.impact = i
	}
	if err := iface.CheckSides(c.impact, w.Old, w.New); err != nil {
		return seedInterface{}, invalid("%v", err)
	}
	for _, s := range []struct {
		w    *seedSpanJSON
		to   **Target
		side Side
	}{{w.Old, &c.old, Old}, {w.New, &c.new, New}} {
		if s.w == nil {
			continue
		}
		t, err := seedSpan(s.side, *s.w)
		if err != nil {
			return seedInterface{}, err
		}
		*s.to = &t
	}
	return c, nil
}

func seedSpan(side Side, w seedSpanJSON) (Target, error) {
	if w.Path == nil {
		return Target{}, invalid("%s range: missing path", side)
	}
	if w.End < w.Start {
		return Target{}, invalid("%s range: end %d is before start %d", side, w.End, w.Start)
	}
	if n := w.End - w.Start + 1; n > MaxQuoteLines {
		return Target{}, invalid("%s range: %d lines; the limit is %d", side, n, MaxQuoteLines)
	}
	t, err := spanTarget(*w.Path, side, w.Start, w.End)
	if err != nil {
		return Target{}, fmt.Errorf("%s range: %w", side, err)
	}
	return t, nil
}

func spanTarget(path string, side Side, start, end int) (Target, error) {
	if start == end {
		return LineTarget(path, side, start)
	}
	return RangeTarget(path, side, start, end)
}

// interfaceProblems reports what is wrong with the seed's interface changes whatever the snapshot.
func interfaceProblems(entries []interfaceEntry) []string {
	var problems []string
	names := map[string]int{}
	for k, e := range entries {
		if e.problem != "" {
			problems = append(problems, fmt.Sprintf("interface change %d: %s", k+1, e.problem))
			continue
		}
		if first, dup := names[e.change.name]; dup {
			problems = append(problems, fmt.Sprintf("interface change %d: name %q is interface change %d's", k+1, e.change.name, first+1))
			continue
		}
		names[e.change.name] = k
	}
	if len(entries) > iface.MaxEntries {
		problems = append(problems, fmt.Sprintf("seed has %d interface changes; the limit is %d", len(entries), iface.MaxEntries))
	}
	return problems
}

// resolveInterface places each well-formed interface change's ranges in the snapshot v checks and
// applies the changed-line rule (REQ-CMT-018). It returns the changes that place, and for each that
// does not, its name and a problem naming its position. Any error is a failure to read the snapshot.
func resolveInterface(ctx context.Context, entries []interfaceEntry, v *validator) ([]iface.Entry, []string, []string, error) {
	var out []iface.Entry
	var problems, dropped []string
	for k, e := range entries {
		if e.problem != "" {
			continue
		}
		c := iface.Entry{Name: e.change.name, Note: e.change.note, Impact: e.change.impact}
		var err error
		for _, s := range []struct {
			t  *Target
			to **iface.Range
		}{{e.change.old, &c.Old}, {e.change.new, &c.New}} {
			if s.t != nil && err == nil {
				*s.to, err = v.interfaceRange(ctx, *s.t)
			}
		}
		if err == nil {
			if rule := iface.ChangedLineRule(c); rule != nil {
				err = invalid("%v", rule)
			}
		}
		if err != nil {
			if _, ok := errors.AsType[*InvalidError](err); !ok {
				return nil, nil, nil, err
			}
			problems = append(problems, fmt.Sprintf("interface change %d: %v", k+1, err))
			dropped = append(dropped, c.Name)
			continue
		}
		out = append(out, c)
	}
	return out, problems, dropped, nil
}

func (v *validator) interfaceRange(ctx context.Context, t Target) (*iface.Range, error) {
	i, err := v.check(ctx, t)
	if err != nil {
		return nil, err
	}
	return v.changedAt(ctx, i, t)
}

// changedAt is the interface range of t, a target v accepted on file i.
func (v *validator) changedAt(ctx context.Context, i int, t Target) (*iface.Range, error) {
	facts, err := v.facts(ctx, i)
	if err != nil {
		return nil, err
	}
	start, end := t.Lines()
	changed := make([]bool, end-start+1)
	for k := range changed {
		changed[k] = facts.ChangedLines(t.side, source.LineRange{Start: start + k, End: start + k}) == 1
	}
	return &iface.Range{Path: t.path, Lines: source.LineRange{Start: start, End: end}, Marks: &iface.Marks{File: i, Changed: changed}}, nil
}

// rangeTarget is the target of r's lines on side.
func rangeTarget(r *iface.Range, side Side) (Target, error) {
	return spanTarget(r.Path, side, r.Lines.Start, r.Lines.End)
}

// carryInterface places from's interface changes in to (REQ-SES-018): each range as a range
// comment's lines are carried over, then the changed-line rule. It returns the changes that place
// and the names of those that do not.
func carryInterface(ctx context.Context, from, to *view, val *validator, diffs map[sideFile]diffResult) ([]iface.Entry, []string, error) {
	var out []iface.Entry
	var dropped []string
	carryRange := func(r *iface.Range, side Side) (*iface.Range, bool, error) {
		if r == nil {
			return nil, true, nil
		}
		target, err := rangeTarget(r, side)
		if err != nil {
			return nil, false, err
		}
		t, j, ok, err := placeLines(ctx, from, to, val, diffs, r.Marks.File, target)
		if err != nil || !ok {
			return nil, false, err
		}
		placed, err := val.changedAt(ctx, j, t)
		return placed, err == nil, err
	}
	for _, c := range from.iface {
		old, okOld, err := carryRange(c.Old, Old)
		if err != nil {
			return nil, nil, err
		}
		nw, okNew, err := carryRange(c.New, New)
		if err != nil {
			return nil, nil, err
		}
		c.Old, c.New = old, nw
		if !okOld || !okNew || iface.ChangedLineRule(c) != nil {
			dropped = append(dropped, c.Name)
			continue
		}
		out = append(out, c)
	}
	return out, dropped, nil
}
