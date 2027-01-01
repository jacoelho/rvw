package diffview

import (
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

const bridgeWidth = 9

type codeKey struct {
	logical, width, left int
	meter                cells.Meter
	palette              theme.Palette
	cursor               theme.Cursor
}

type codeRow struct {
	text string
	key  codeKey
}

type pane struct {
	painted []codeRow
	index   []int // screen order to logical row
	rank    []int // number of displayed rows before each logical row
	code    bool  // whether it displays a line of code
}

func (r row) visibleOn(s Side) bool {
	if r.box() {
		return r.side == s
	}
	if r.kind == rowLine || r.kind == rowWrap || r.kind == rowNoEOL {
		return s == Old && r.old != nil || s == New && r.new != nil
	}
	return true
}

func (r row) paint(s Side) theme.Change {
	switch {
	case r.kind != rowLine && r.kind != rowWrap || r.old == r.new:
		return theme.Unchanged
	case r.old == nil:
		return theme.SplitAdded
	case r.new == nil:
		return theme.SplitDeleted
	case s == New:
		return theme.ModifiedNew
	default:
		return theme.ModifiedOld
	}
}

func (m *Model) project() {
	m.panes = [2]pane{}
	m.bands = nil
	m.departed, m.landed = 0, 0
	if !m.split {
		return
	}
	for s := range m.panes {
		p := &m.panes[s]
		p.index = make([]int, 0, len(m.rows))
		p.rank = make([]int, len(m.rows)+1)
		for i, r := range m.rows {
			if r.visibleOn(Side(s)) {
				p.index = append(p.index, i)
				p.code = p.code || r.kind == rowLine
			}
			p.rank[i+1] = len(p.index)
		}
	}
	for i := 0; i < len(m.rows); {
		change := m.rows[i].paint(Old)
		oneSided := change == theme.SplitAdded || change == theme.SplitDeleted
		j := i + 1
		for k := j; k < len(m.rows); k++ {
			if m.rows[k].paint(Old) == change {
				j = k + 1
			} else if !oneSided || !m.rows[k].box() {
				break
			}
		}
		if change != theme.Unchanged {
			m.bands = append(m.bands, band{i, j, change})
		}
		i = j
	}
}

func (m *Model) rank(i int, s Side) int {
	if !m.split {
		return i
	}
	return m.panes[s].rank[i]
}

func (m *Model) origin(s Side) int {
	if !m.split {
		return m.top
	}
	p := m.panes[s]
	return min(p.rank[m.top], max(0, len(p.index)-m.page))
}

func (m *Model) logical(pos int, s Side) int {
	if !m.split {
		return rows.Clamp(pos, len(m.rows))
	}
	p := m.panes[s]
	if len(p.index) == 0 {
		return 0
	}
	return p.index[rows.Clamp(pos, len(p.index))]
}

func (m *Model) at(y int, s Side) int {
	pos := m.origin(s) + y
	if !m.split {
		return pos
	}
	if pos >= len(m.panes[s].index) {
		return len(m.rows)
	}
	return m.panes[s].index[pos]
}

func (m *Model) placeTop(i, above int, s Side) {
	pos := m.rank(i, s) - above
	if pos <= 0 {
		m.top = 0
		return
	}
	m.top = m.logical(pos, s)
}

func (m *Model) shows(i int, s Side) bool {
	y := m.rank(i, s) - m.origin(s)
	return 0 <= y && y < m.page
}

func (m *Model) keepVisible(i int) {
	if !m.split {
		m.top = rows.Scroll(m.top, i, m.page, len(m.rows))
		return
	}
	focused := m.side
	if r := m.rows[i]; r.box() {
		focused = r.side
	}
	if m.shows(i, focused) {
		return
	}
	m.top = min(m.top, i)
	for _, s := range []Side{Old, New} {
		if m.rows[i].visibleOn(s) && m.rank(i, s) >= m.origin(s)+m.page {
			m.placeTop(i, m.page-1, s)
		}
	}
}

func (p pane) after(count int) int {
	if count <= 0 {
		return 0
	}
	return p.index[count-1] + 1
}

// Until one pane reaches its last page, every logical row moves at least one
// pane. From there only rows in the remaining pane count as wheel steps.
func (m *Model) wheel(n int) {
	oldPane, newPane := m.panes[Old], m.panes[New]
	oldEnd, newEnd := oldPane.after(len(oldPane.index)-m.page), newPane.after(len(newPane.index)-m.page)
	pivot := min(oldEnd, newEnd)
	moving := New
	if oldEnd > newEnd {
		moving = Old
	}
	base := m.rank(pivot, moving)
	position := min(m.top, pivot) + max(0, m.origin(moving)-base)
	next := max(0, position+n)
	if next <= pivot {
		m.top = next
	} else {
		p := m.panes[moving]
		count := min(base+next-pivot, len(p.index)-m.page)
		m.top = p.after(count)
	}
	if m.selecting || m.inset != nil || m.shows(m.cursor, m.side) {
		return
	}
	y := m.rank(m.cursor, m.side) - m.origin(m.side)
	index := m.panes[m.side].index
	at := m.origin(m.side) + rows.Clamp(y, m.page)
	if y < 0 {
		for k := at; k < min(at+m.page, len(index)); k++ {
			if !m.rows[index[k]].continues() {
				at = k
				break
			}
		}
	}
	m.cursor = m.headOf(m.logical(at, m.side))
	m.departed, m.landed = 0, 0
}
