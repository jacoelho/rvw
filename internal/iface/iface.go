// Package iface owns interface changes: the agent's entries and their rules (REQ-CMT-018), the
// changes an Extractor derives from the code (REQ-API-001 to REQ-API-006), and how the two join in
// one list (REQ-NAV-019). Language rules live in the extractors, one package per language.
package iface

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/jacoelho/rvw/internal/source"
)

// Limits of the agent's entries (REQ-CMT-018) and of derived changes (REQ-API-005).
const (
	MaxEntries           = 500
	MaxNameBytes   int64 = 200
	MaxDerived           = 5000
	MaxReportBytes int64 = 16 << 20
	MaxRowBytes    int64 = (256 << 10) - 4096
)

// Impact is an agent's assessment.
type Impact string

// Impacts. ImpactNone is an agent entry that claims none.
const (
	ImpactNone       Impact = ""
	ImpactBreaking   Impact = "breaking"
	ImpactAdditive   Impact = "additive"
	ImpactCompatible Impact = "compatible"
)

// ParseImpact returns the impact an agent entry names.
func ParseImpact(s string) (Impact, error) {
	switch i := Impact(s); i {
	case ImpactBreaking, ImpactAdditive, ImpactCompatible:
		return i, nil
	default:
		return ImpactNone, fmt.Errorf("impact %q is not breaking, additive or compatible", s)
	}
}

// Status is whether an interface change adds, removes or modifies its subject.
type Status string

// Statuses.
const (
	Added    Status = "added"
	Removed  Status = "removed"
	Modified Status = "modified"
)

// StatusOf is Added with a new side alone, Removed with an old side alone, Modified with both.
func StatusOf(hasOld, hasNew bool) Status {
	switch {
	case !hasOld:
		return Added
	case !hasNew:
		return Removed
	default:
		return Modified
	}
}

// Range is one side's lines of an interface change, in the file the snapshot shows at Path.
// Marks is nil for lines in a file the change does not touch.
type Range struct {
	Marks *Marks
	Path  string
	Lines source.LineRange
}

// Marks places a Range in changed file File: Changed[k] reports that the change removes (old
// side) or adds (new side) the range's k-th line. It covers the lines a quote of the range shows,
// which for a derived range may be fewer than the range's.
type Marks struct {
	Changed       []bool
	File          int
	ContextBefore int // number of unchanged lines before this range in the patch
	RunOffset     int // first line’s offset inside its run of removals or additions
}

func (r *Range) changedCount() int {
	if r == nil || r.Marks == nil {
		return 0
	}
	n := 0
	for _, c := range r.Marks.Changed {
		if c {
			n++
		}
	}
	return n
}

func (r *Range) String() string {
	if r.Lines.Start == r.Lines.End {
		return fmt.Sprintf("%s:%d", r.Path, r.Lines.Start)
	}
	return fmt.Sprintf("%s:%d-%d", r.Path, r.Lines.Start, r.Lines.End)
}

// Entry is one of the agent's interface changes (REQ-CMT-018). At least one of Old and New is set,
// and each is in a changed file.
type Entry struct {
	Old, New *Range
	Name     string
	Note     string
	Impact   Impact
}

// Status follows the entry's ranges (Definitions: Interface change).
func (e Entry) Status() Status { return StatusOf(e.Old != nil, e.New != nil) }

// CheckName reports what is wrong with an entry's name.
func CheckName(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("blank name")
	}
	if int64(len(s)) > MaxNameBytes {
		return fmt.Errorf("name is %d bytes; the limit is %d", len(s), MaxNameBytes)
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return errors.New("name holds a control character")
	}
	return nil
}

// CheckSides reports what is wrong with an entry that has ranges old and nw, either nil when
// absent, and impact, whatever the snapshot.
func CheckSides[R any](impact Impact, old, nw *R) error {
	if old == nil && nw == nil {
		return errors.New("neither an old nor a new range")
	}
	if impact == ImpactAdditive && nw == nil {
		return errors.New("an additive change needs a new range")
	}
	return nil
}

// ChangedLineRule is REQ-CMT-018's rule for a placed entry: a range alone holds only lines the
// change removes or adds; two ranges hold at least one between them.
func ChangedLineRule(e Entry) error {
	switch e.Status() {
	case Added:
		if e.New.changedCount() < len(e.New.Marks.Changed) {
			return fmt.Errorf("new range %s holds a line the change does not add", e.New)
		}
	case Removed:
		if e.Old.changedCount() < len(e.Old.Marks.Changed) {
			return fmt.Errorf("old range %s holds a line the change does not remove", e.Old)
		}
	case Modified:
		if e.Old.changedCount()+e.New.changedCount() == 0 {
			return errors.New("neither range holds a removed or added line")
		}
	}
	return nil
}
