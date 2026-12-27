package review

import (
	"fmt"

	"github.com/jacoelho/rvw/internal/source"
)

// draftVersion is the persisted draft format. A draft of another version is moved aside, not
// migrated.
const draftVersion = 2

// draftFile is the persisted draft. Its types belong to this format alone, so a change to the
// agent-facing formats cannot silently change it. Comments are revalidated on load.
type draftFile struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Version        int            `json:"version"`
	Comments       []draftComment `json:"comments"`
	Summary        string         `json:"summary"`
	Viewed         []viewedFile   `json:"viewed"`
	HideWhitespace bool           `json:"hide_whitespace,omitzero"`
}

type draftComment struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	ID     string      `json:"id"`
	Author string      `json:"author"`
	Target draftTarget `json:"target"`
	Body   string      `json:"body"`
	Seq    int64       `json:"seq"`
	// CopiedFrom is the earlier comment Still applies copied, opaque to the draft (REQ-CMT-011).
	CopiedFrom string `json:"copied_from,omitzero"`
}

type draftTarget struct {
	Kind  string `json:"kind"`
	Path  string `json:"path,omitzero"`
	Side  string `json:"side,omitzero"`
	Start int    `json:"start,omitzero"`
	End   int    `json:"end,omitzero"`
}

// viewedFile keys a viewed mark by the file's paths, which are unique within a snapshot, and
// records whether whitespace was hidden when it was set.
type viewedFile struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	OldPath    string `json:"old_path"`
	NewPath    string `json:"new_path"`
	Whitespace bool   `json:"whitespace,omitzero"`
	// Version is an outdated mark's file version; absent for a mark on the snapshot's version.
	Version viewedVersion `json:"version,omitzero"`
}

// viewedVersion is a file version; an absent side has neither mode nor blob.
type viewedVersion struct {
	OldMode string `json:"old_mode,omitzero"`
	OldBlob string `json:"old_blob,omitzero"`
	NewMode string `json:"new_mode,omitzero"`
	NewBlob string `json:"new_blob,omitzero"`
}

func viewedFileOf(f source.ChangedFile, m mark) viewedFile {
	vf := viewedFile{OldPath: f.OldPath, NewPath: f.NewPath, Whitespace: m.whitespace}
	if v := m.version; m.outdated(f) {
		vf.Version = viewedVersion{
			OldMode: string(v.Old.Mode), OldBlob: v.Old.ID, NewMode: string(v.New.Mode), NewBlob: v.New.ID,
		}
	}
	return vf
}

// mark is vf's mark on file f, whose paths are vf's.
func (vf viewedFile) mark(f source.ChangedFile) (mark, error) {
	m := mark{version: f.Version(), whitespace: vf.Whitespace}
	if vf.Version == (viewedVersion{}) {
		return m, nil
	}
	v := source.FileVersion{
		Old: source.Blob{Mode: source.FileMode(vf.Version.OldMode), ID: vf.Version.OldBlob},
		New: source.Blob{Mode: source.FileMode(vf.Version.NewMode), ID: vf.Version.NewBlob},
	}
	if err := v.Validate(f.OldPath, f.NewPath); err != nil {
		return mark{}, invalid("viewed file %q: %v", f.Path(), err)
	}
	m.version = v
	return m, nil
}

func draftTargetOf(t Target) draftTarget {
	return draftTarget{Kind: string(t.Kind()), Path: t.path, Side: string(t.side), Start: t.start, End: t.end}
}

func (d draftTarget) target() (Target, error) {
	switch TargetKind(d.Kind) {
	case TargetReview:
		if d != (draftTarget{Kind: d.Kind}) {
			return Target{}, invalid("a review target takes no path, side or lines")
		}
		return ReviewTarget(), nil
	case TargetFile:
		if d.Side != "" || d.Start != 0 || d.End != 0 {
			return Target{}, invalid("a file target takes no side or lines")
		}
		return FileTarget(d.Path)
	case TargetLine:
		if d.End != d.Start {
			return Target{}, invalid("a line target ends where it starts")
		}
		return LineTarget(d.Path, Side(d.Side), d.Start)
	case TargetRange:
		return RangeTarget(d.Path, Side(d.Side), d.Start, d.End)
	default:
		return Target{}, invalid("unknown target kind %q", d.Kind)
	}
}

func authorOf(s string) (Author, error) {
	switch a := Author(s); a {
	case Human, Agent:
		return a, nil
	default:
		return "", invalid("unknown author %q", s)
	}
}

// encode is st, whose file indexes refer to snap, as a draft file; comments are in result order.
func encode(snap *source.Snapshot, st state) draftFile {
	d := draftFile{
		Version: draftVersion, Summary: st.summary, HideWhitespace: st.hideWhitespace,
		Comments: make([]draftComment, 0, len(st.comments)), Viewed: []viewedFile{},
	}
	for i := range snap.FileCount() {
		if m, ok := st.viewed[i]; ok {
			d.Viewed = append(d.Viewed, viewedFileOf(snap.File(i), m))
		}
	}
	for _, c := range sorted(st) {
		d.Comments = append(d.Comments, draftComment{
			ID: c.ID, Author: string(c.Author), Target: draftTargetOf(c.Target), Body: c.Body, Seq: c.Seq,
			CopiedFrom: c.CopiedFrom,
		})
	}
	return d
}

// commentError places a draft comment's problem.
func commentError(id string, err error) error { return fmt.Errorf("comment %q: %w", id, err) }
