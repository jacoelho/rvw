package diffview

import (
	"fmt"
	"slices"

	"github.com/jacoelho/rvw/internal/reviewapi"
)

type rowKind uint8

const (
	rowNote rowKind = iota
	rowGap
	rowHidden // a hunk of only whitespace, which stands for all its lines
	rowHunk
	rowLine
	rowWrap // the rest of a wrapped line
	rowNoEOL
	rowCardHead
	rowCardText
	rowCardEnd
	rowInset
)

// row is a row of the view. A row of the unified view holds one line: a context line is both old and
// new, and a changed line is only one. Side by side, a row holds the line of each side.
type row struct {
	old, new *reviewapi.Line // of a line, and of the line that a no-end-of-line row is about
	card     *card
	text     string        // of a note, a gap, a hunk row or a card
	gap      reviewapi.Gap // the lines that a gap row stands for
	hunk     int           // the index of the hunk of a hunk row
	part     int           // which row of its line, its card or the inset it is
	side     Side          // of a card or the inset
	kind     rowKind
}

// card is a comment as a box between the rows.
type card struct {
	comment         *reviewapi.Comment // nil for one of an earlier review
	id, title, text string
	at              Lines
}

func (r row) commentHead() bool { return r.kind == rowCardHead && r.card.comment != nil }

func (r row) startsHunk() bool { return r.kind == rowHunk || r.kind == rowHidden }

// box reports whether the row is not part of the diff itself.
func (r row) box() bool { return r.kind >= rowCardHead }

// continues reports whether the cursor belongs on an earlier row of the same line or card.
func (r row) continues() bool { return r.kind == rowWrap || r.kind == rowCardEnd }

// Lines are the lines Start to End of one side. The zero Lines stand for the whole file.
type Lines struct {
	Start, End int
	Side       Side
}

func (l Lines) wholeFile() bool { return l.End == 0 }

// line returns the line below which a box about l goes.
func (l Lines) line() Lines { return Lines{Start: l.End, End: l.End, Side: l.Side} }

// LinesOf returns what a comment is about.
func LinesOf(c *reviewapi.Comment) Lines {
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

// box is a card, or the inset when it has none.
type box struct {
	card  *card
	at    Lines
	drawn bool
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
	count := 2*len(m.diff.Hunks) + 1
	for _, h := range m.diff.Hunks {
		for _, b := range h.Blocks {
			count += len(b.Context) + len(b.Changes)
		}
	}
	l.rows = make([]row, 0, count)
	for _, e := range m.earlier {
		l.add(&card{id: e.ID, title: e.Title, text: e.Text, at: e.At}, e.At)
	}
	open := m.inset != nil
	for i := range m.comments {
		c := &m.comments[i]
		if open && c.ID == m.inset.Replaces {
			l.add(nil, m.inset.At)
			open = false
			continue
		}
		at := LinesOf(c)
		l.add(&card{comment: c, id: c.ID, title: AuthorName(c.Author) + "  " + at.String(), text: c.Body, at: at}, at)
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
	m.project()
}

// add places a box at lines. The changes since a review have other lines on the old side than the comments
// there are about, so those stand with the comments on the file.
func (l *layout) add(c *card, at Lines) {
	if !l.view.takes(at) {
		at = Lines{}
	}
	b := &box{card: c, at: at}
	l.boxes = append(l.boxes, b)
	l.byLine[at.line()] = append(l.byLine[at.line()], b)
}

// draw adds the rows of a box that has none yet.
func (l *layout) draw(b *box) {
	if b.drawn {
		return
	}
	b.drawn = true
	if b.card == nil {
		for i := range l.view.inset.Rows {
			l.rows = append(l.rows, row{kind: rowInset, part: i, side: b.at.Side})
		}
		return
	}
	part := 0
	put := func(kind rowKind, text string) {
		l.rows = append(l.rows, row{kind: kind, card: b.card, text: text, part: part, side: b.at.Side})
		part++
	}
	put(rowCardHead, b.card.title)
	for _, text := range l.view.meter.Wrap(b.card.text, l.view.BoxWidth()-2) {
		put(rowCardText, text)
	}
	put(rowCardEnd, "")
}

// AuthorName names who wrote a comment.
func AuthorName(a reviewapi.Author) string {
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
	switch d.SinceUnavailable {
	case reviewapi.SinceMissing:
		l.note("The previously viewed version is unavailable; showing all changes.")
	case reviewapi.SinceNotText:
		l.note("Changes since the previous view cannot be shown as lines for this file; showing all changes.")
	case "":
	}
	for i := range d.Hunks {
		h := &d.Hunks[i]
		l.gap(h.GapBefore)
		if l.hides(i) {
			l.rows = append(l.rows, row{kind: rowHidden, hunk: i, text: "⋯ " + lineCount(h.ChangedRows) + " changed only in whitespace"})
			continue
		}
		l.rows = append(l.rows, row{kind: rowHunk, hunk: i, text: h.Header})
		for j := range h.Blocks {
			l.block(&h.Blocks[j])
		}
	}
	l.gap(d.GapAfter)
}

func (l *layout) note(text string) { l.rows = append(l.rows, row{kind: rowNote, text: text}) }

// hides reports whether hunk i stands as one row: it changes only whitespace, the user has not opened it, and
// no box is at its lines.
func (l *layout) hides(i int) bool {
	d := &l.view.diff
	if !l.view.hides(i) {
		return false
	}
	return !slices.ContainsFunc(l.boxes, func(b *box) bool { return !b.at.wholeFile() && hunkHas(&d.Hunks[i], b.at.line()) })
}

func (m *Model) hides(i int) bool {
	return i < len(m.diff.WsOnly) && m.diff.WsOnly[i] && !m.unhidden[i]
}

func hunkHas(h *reviewapi.Hunk, at Lines) bool {
	for i := range h.Blocks {
		b := &h.Blocks[i]
		for j := range b.Context {
			line := &b.Context[j]
			if (row{old: line, new: line}).lines(at.Side) == at {
				return true
			}
		}
		for _, change := range b.Changes {
			if (row{old: change.Old, new: change.New}).lines(at.Side) == at {
				return true
			}
		}
	}
	return false
}

func lineCount(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

// gap adds the lines of a gap that are loaded, and a row for each run of those that are not.
func (l *layout) gap(g *reviewapi.Gap) {
	if g == nil {
		return
	}
	context := l.view.context
	for n := g.From; n <= g.To; {
		if line := context[n]; line != nil {
			l.line(line, line)
			n++
			continue
		}
		rest := reviewapi.Gap{From: n, To: g.To, OldFrom: g.OldFrom + n - g.From}
		if len(context) > 0 {
			for rest.To = n; rest.To < g.To && context[rest.To+1] == nil; {
				rest.To++
			}
		}
		l.unloaded(rest)
		n = rest.To + 1
	}
}

func (l *layout) unloaded(g reviewapi.Gap) {
	text := "⋯ 1 unchanged line"
	if n := g.To - g.From + 1; n > 1 {
		text = fmt.Sprintf("⋯ %d unchanged lines", n)
	}
	if l.view.diff.Scope == reviewapi.ScopeSince {
		text += " since then"
	}
	l.rows = append(l.rows, row{kind: rowGap, gap: g, text: text})
	for _, b := range l.boxes {
		if inGap(g, b.at.line()) {
			l.draw(b)
		}
	}
}

func inGap(g reviewapi.Gap, at Lines) bool {
	from := g.From
	if at.Side == Old {
		from = g.OldFrom
	}
	return from <= at.End && at.End <= from+g.To-g.From
}

func (l *layout) block(b *reviewapi.Block) {
	for i := range b.Context {
		l.line(&b.Context[i], &b.Context[i])
	}
	if l.view.split {
		for _, change := range b.Changes {
			l.line(change.Old, change.New)
		}
		return
	}
	for _, change := range b.Changes {
		if change.Old != nil {
			l.line(change.Old, nil)
		}
	}
	for _, change := range b.Changes {
		if change.New != nil {
			l.line(nil, change.New)
		}
	}
}

func (l *layout) line(before, after *reviewapi.Line) {
	l.rows = append(l.rows, row{kind: rowLine, old: before, new: after})
	for part := 1; part < l.view.rowsOf(before, after); part++ {
		l.rows = append(l.rows, row{kind: rowWrap, old: before, new: after, part: part})
	}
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

// rowsOf returns the rows that a line takes, or a pair of lines side by side.
func (m *Model) rowsOf(before, after *reviewapi.Line) int {
	if !m.wrap {
		return 1
	}
	n := 1
	for _, half := range []struct {
		line *reviewapi.Line
		room int
	}{{before, m.room(Old)}, {after, m.room(New)}} {
		if half.line != nil && half.room > 0 {
			n = max(n, (m.meter.LineWidth(half.line.Text)+half.room-1)/half.room)
		}
	}
	return n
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
