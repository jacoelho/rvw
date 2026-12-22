package diffview

import (
	"fmt"

	"github.com/jacoelho/rvw/internal/reviewapi"
)

type rowKind uint8

const (
	rowNote rowKind = iota
	rowHunk
	rowLine
	rowNoEOL
	rowCardHead
	rowCardText
	rowCardEnd
	rowInset
)

// row is a row of the view. A row of the unified view holds one line: a context line is both old and
// new, and a changed line is only one. Side by side, a row holds the line of each side.
type row struct {
	old, new *reviewapi.Line    // of a line, and of the line that a no-end-of-line row is about
	comment  *reviewapi.Comment // of a card
	text     string             // of a note, a hunk row or a card
	part     int                // which row of its card or of the inset it is
	side     Side               // of a card or the inset
	kind     rowKind
}

// box reports whether the row is not part of the diff itself.
func (r row) box() bool { return r.kind >= rowCardHead }

// Lines are the lines Start to End of one side. The zero Lines stand for the whole file.
type Lines struct {
	Start, End int
	Side       Side
}

func (l Lines) wholeFile() bool { return l.End == 0 }

// line returns the line below which a box about l goes.
func (l Lines) line() Lines { return Lines{Start: l.End, End: l.End, Side: l.Side} }

// linesOf returns what a comment is about.
func linesOf(c *reviewapi.Comment) Lines {
	side := New
	if c.Target.Side == reviewapi.Old {
		side = Old
	}
	switch c.Target.Kind {
	case reviewapi.TargetLine:
		return Lines{Start: c.Target.Line, End: c.Target.Line, Side: side}
	case reviewapi.TargetRange:
		return Lines{Start: c.Target.Start, End: c.Target.End, Side: side}
	case reviewapi.TargetFile, reviewapi.TargetReview:
	}
	return Lines{}
}

// box is a card, or the inset when it has no comment.
type box struct {
	comment *reviewapi.Comment
	at      Lines
	drawn   bool
}

// layout builds the rows of a view. Each box goes below its line, and below the row of the gap that hides
// its line.
type layout struct {
	view   *Model
	byLine map[Lines][]*box
	boxes  []*box
	rows   []row
}

func (m *Model) lay() {
	l := layout{view: m, byLine: make(map[Lines][]*box)}
	open := m.inset != nil
	for i := range m.comments {
		c := &m.comments[i]
		if open && c.ID == m.inset.Replaces {
			l.add(nil, m.inset.At)
			open = false
			continue
		}
		l.add(c, linesOf(c))
	}
	if open {
		l.add(nil, m.inset.At)
	}
	for _, b := range l.boxes {
		if b.at.wholeFile() {
			l.draw(b)
		}
	}
	l.diff()
	for _, b := range l.boxes {
		l.draw(b)
	}
	m.rows = l.rows
}

func (l *layout) add(c *reviewapi.Comment, at Lines) {
	b := &box{comment: c, at: at}
	l.boxes = append(l.boxes, b)
	l.byLine[at.line()] = append(l.byLine[at.line()], b)
}

// draw adds the rows of a box that has none yet.
func (l *layout) draw(b *box) {
	if b.drawn {
		return
	}
	b.drawn = true
	if b.comment == nil {
		for i := range l.view.inset.Rows {
			l.rows = append(l.rows, row{kind: rowInset, part: i, side: b.at.Side})
		}
		return
	}
	part := 0
	put := func(kind rowKind, text string) {
		l.rows = append(l.rows, row{kind: kind, comment: b.comment, text: text, part: part, side: b.at.Side})
		part++
	}
	put(rowCardHead, authorName(b.comment.Author)+"  "+b.at.String())
	for _, text := range l.view.meter.Wrap(b.comment.Body, l.view.BoxWidth()-2) {
		put(rowCardText, text)
	}
	put(rowCardEnd, "")
}

func authorName(a reviewapi.Author) string {
	if a == reviewapi.Agent {
		return "Agent"
	}
	return "You"
}

// String names the lines as a card's title does: new 17, or old 3-5.
func (l Lines) String() string {
	side := "new"
	if l.Side == Old {
		side = "old"
	}
	switch {
	case l.wholeFile():
		return "file"
	case l.Start == l.End:
		return fmt.Sprintf("%s %d", side, l.End)
	}
	return fmt.Sprintf("%s %d-%d", side, l.Start, l.End)
}

func (l *layout) diff() {
	for _, text := range l.view.notes {
		l.note(text)
	}
	if l.view.notes != nil {
		return
	}
	d := &l.view.diff
	if d.Large {
		l.note("Large file: shown without syntax highlighting or context expansion.")
	}
	for i := range d.Hunks {
		h := &d.Hunks[i]
		l.gap(h.GapBefore)
		l.rows = append(l.rows, row{kind: rowHunk, text: h.Header})
		for j := range h.Blocks {
			l.block(&h.Blocks[j])
		}
	}
	l.gap(d.GapAfter)
}

func (l *layout) note(text string) { l.rows = append(l.rows, row{kind: rowNote, text: text}) }

func (l *layout) gap(g *reviewapi.Gap) {
	if g == nil {
		return
	}
	if n := g.To - g.From + 1; n == 1 {
		l.note("⋯ 1 unchanged line")
	} else {
		l.note(fmt.Sprintf("⋯ %d unchanged lines", n))
	}
	for _, b := range l.boxes {
		from := g.From
		if b.at.Side == Old {
			from = g.OldFrom
		}
		if from <= b.at.End && b.at.End <= from+g.To-g.From {
			l.draw(b)
		}
	}
}

func (l *layout) block(b *reviewapi.Block) {
	for i := range b.Context {
		l.line(&b.Context[i], &b.Context[i])
	}
	if !l.view.split {
		for i := range b.Del {
			l.line(&b.Del[i], nil)
		}
		for i := range b.Add {
			l.line(nil, &b.Add[i])
		}
		return
	}
	for i := range max(len(b.Del), len(b.Add)) {
		var before, after *reviewapi.Line
		if i < len(b.Del) {
			before = &b.Del[i]
		}
		if i < len(b.Add) {
			after = &b.Add[i]
		}
		l.line(before, after)
	}
}

func (l *layout) line(before, after *reviewapi.Line) {
	l.rows = append(l.rows, row{kind: rowLine, old: before, new: after})
	if (before != nil && before.NoEOL) || (after != nil && after.NoEOL) {
		l.rows = append(l.rows, row{kind: rowNoEOL, old: ending(before), new: ending(after)})
	}
	if len(l.byLine) == 0 {
		return
	}
	for _, side := range []Side{Old, New} {
		at := row{kind: rowLine, old: before, new: after}.lines(side)
		for _, b := range l.byLine[at] {
			if !at.wholeFile() {
				l.draw(b)
			}
		}
	}
}

// ending returns the line when it has no end.
func ending(line *reviewapi.Line) *reviewapi.Line {
	if line == nil || !line.NoEOL {
		return nil
	}
	return line
}

// lines returns the line that the row shows of a side, and the zero Lines when it shows none.
func (r row) lines(side Side) Lines {
	n := 0
	switch {
	case side == Old && r.old != nil:
		n = r.old.Old
	case side == New && r.new != nil:
		n = r.new.New
	}
	if n == 0 {
		return Lines{}
	}
	return Lines{Start: n, End: n, Side: side}
}

func describe(f reviewapi.File, d reviewapi.FileDiff) []string {
	var out []string
	switch d.Kind {
	case reviewapi.KindBinary:
		out = append(out, "Binary file: no line diff.")
	case reviewapi.KindSubmodule:
		out = append(out, "Submodule change: no line diff.")
	case reviewapi.KindModeOnly:
		out = append(out, "Mode change only.")
	case reviewapi.KindUnavailable:
		out = append(out, "Unavailable: a blob of this file is missing from the local object database.")
	case reviewapi.KindText:
	}
	side := func(name, path, mode string, s reviewapi.FileSide) {
		if path == "" {
			return
		}
		text := name + ": " + path
		if mode != "" {
			text += " (mode " + mode + ")"
		}
		if s.Present && d.Kind == reviewapi.KindBinary {
			text += fmt.Sprintf(", %d bytes", s.Size)
		}
		out = append(out, text)
	}
	side("old", f.OldPath, f.OldMode, d.Old)
	side("new", f.NewPath, f.NewMode, d.New)
	return out
}
