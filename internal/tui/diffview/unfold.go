package diffview

import (
	"github.com/jacoelho/rvw/internal/reviewapi"
)

// unfoldStep is the most lines of a gap that Unfold asks for, and around the most lines that GoTo asks for on
// each side of a line.
const (
	unfoldStep = 50
	around     = 3
)

// CanUnfold reports whether the row at the cursor stands for lines that Unfold shows.
func (m *Model) CanUnfold() bool {
	if len(m.rows) == 0 {
		return false
	}
	kind := m.rows[m.cursor].kind
	return kind == rowHidden || kind == rowGap && !m.diff.Large
}

// Unfold shows what the row at the cursor stands for. For lines that the diff leaves out it returns their first
// and last number on the new side, which the caller loads and gives to AddContext, and otherwise 0, 0.
func (m *Model) Unfold() (from, to int) {
	if !m.CanUnfold() {
		return 0, 0
	}
	r := m.rows[m.cursor]
	if r.kind == rowHidden {
		m.relay(func() { m.unhidden[r.hunk] = true })
		return 0, 0
	}
	switch {
	case r.gap.To-r.gap.From < unfoldStep:
		return r.gap.From, r.gap.To
	case r.gap.From == 1:
		return r.gap.To - unfoldStep + 1, r.gap.To
	}
	return r.gap.From, r.gap.From + unfoldStep - 1
}

// AddContext shows lines that the diff leaves out. Model keeps lines, so the caller must not change them.
func (m *Model) AddContext(lines []reviewapi.Line) {
	m.relay(func() {
		for i := range lines {
			m.context[lines[i].New] = &lines[i]
		}
	})
}

// Reach says how far GoTo came.
type Reach uint8

// The reaches: the cursor is on the line; the line is among lines that must be loaded first; the file has no
// such line; or the diff cannot show it.
const (
	Reached Reach = iota
	Unloaded
	PastEnd
	Outside
)

// GoTo moves the cursor to the first line of at, in the middle of the view. When the diff leaves the line out,
// it returns Unloaded with the lines, numbered on the new side, that AddContext needs before GoTo is called
// again.
func (m *Model) GoTo(at Lines) (reach Reach, from, to int) {
	at.End = at.Start
	for i := range m.diff.Hunks {
		if m.hides(i) && hunkHas(&m.diff.Hunks[i], at) {
			m.relay(func() { m.unhidden[i] = true })
			break
		}
	}
	if i := m.index(func(r row) bool { return r.kind == rowLine && r.lines(at.Side) == at }); i >= 0 {
		m.side = at.Side
		m.placeTop(i, m.page/2, m.side)
		m.goTo(i)
		return Reached, 0, 0
	}
	lines := m.diff.New.Lines
	if at.Side == Old {
		lines = m.diff.Old.Lines
	}
	if m.diff.Kind == reviewapi.KindText && at.Start > lines {
		return PastEnd, 0, 0
	}
	i := m.index(func(r row) bool { return r.kind == rowGap && inGap(r.gap, at) })
	if i < 0 || m.diff.Large {
		return Outside, 0, 0
	}
	g, line := m.rows[i].gap, at.Start
	if at.Side == Old {
		line += g.From - g.OldFrom
	}
	return Unloaded, max(g.From, line-around), min(g.To, line+around)
}
