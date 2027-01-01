package diffview

import (
	"slices"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/tui/theme"
)

type band struct {
	start, end int
	change     theme.Change
}

type stroke struct {
	change, underline theme.Change
	mark              rune
}

type bridgeGrid [][bridgeWidth]stroke

// A long run in one pane can collapse to a single boundary in the other.
// Look up only the bands touched by visible rows and their trailing edges.
func (m *Model) visibleBands() []int {
	var found []int
	for _, s := range []Side{Old, New} {
		for y := range m.page {
			i := m.at(y, s)
			if i >= len(m.rows) {
				break
			}
			k := sort.Search(len(m.bands), func(k int) bool { return m.bands[k].end > i })
			if k == len(m.bands) {
				break
			}
			for ; k < len(m.bands) && m.bands[k].start <= i+1; k++ {
				found = append(found, k)
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func (m *Model) bridge(t theme.Theme) []string {
	grid := make(bridgeGrid, m.page)
	var lanes [bridgeWidth]int
	for _, k := range m.visibleBands() {
		b := m.bands[k]
		left, right := m.rank(b.start, Old)-m.origin(Old), m.rank(b.start, New)-m.origin(New)
		switch b.change {
		case theme.SplitAdded:
			left--
		case theme.SplitDeleted:
			right--
		case theme.ModifiedOld, theme.ModifiedNew, theme.Unchanged, theme.Added, theme.Deleted:
			height := b.end - b.start
			if max(left, right) < min(left, right)+height {
				grid.fill(max(left, right), min(left, right)+height)
				continue
			}
			if left < right {
				left += height - 1
			} else {
				right += height - 1
			}
		}
		grid.link(b.change, left, right, &lanes)
	}
	lines := make([]string, m.page)
	for i, row := range grid {
		if i > 0 && row == grid[i-1] {
			lines[i] = lines[i-1]
		} else {
			lines[i] = drawBand(t, row)
		}
	}
	return lines
}

func (g bridgeGrid) fill(start, end int) {
	for y := max(0, start); y < min(end, len(g)); y++ {
		for x := range bridgeWidth {
			g[y][x] = stroke{change: theme.ModifiedOld, mark: ' '}
		}
	}
}

func (g bridgeGrid) put(x, y int, c theme.Change, r rune) {
	if y < 0 || y >= len(g) {
		return
	}
	if g[y][x].mark == 0 || (x == 0 || x == bridgeWidth-1) && r != '─' {
		g[y][x] = stroke{change: c, mark: r}
	} else if c == theme.SplitAdded || c == theme.SplitDeleted {
		g[y][x].underline = c
	}
}

// Earlier upward paths pass on the left of later ones. Downward paths
// need the reverse order to keep horizontal arms from crossing.
func (g bridgeGrid) link(c theme.Change, left, right int, lanes *[bridgeWidth]int) {
	lo, hi := min(left, right), max(left, right)
	if hi < 0 || lo >= len(g) {
		return
	}
	a, b, turnLeft, turnRight := '◤', '◢', '┘', '┌'
	if left < right {
		a, b, turnLeft, turnRight = '◣', '◥', '┐', '└'
	}
	if c == theme.SplitAdded {
		a = '─'
	}
	if c == theme.SplitDeleted {
		b = '─'
	}
	g.put(0, left, c, a)
	g.put(bridgeWidth-1, right, c, b)
	if left == right {
		for x := 1; x < bridgeWidth-1; x++ {
			g.put(x, left, c, '─')
		}
		return
	}
	lane := 2
	for x := 1; x < bridgeWidth-1; x++ {
		if lanes[x] > max(0, lo) {
			lane = max(lane, x+1)
		}
	}
	if lane >= bridgeWidth-1 {
		return
	}
	lanes[lane] = hi + 1
	if left < right {
		lane = bridgeWidth - 1 - lane
	}
	for x := 1; x < lane; x++ {
		g.put(x, left, c, '─')
	}
	g.put(lane, left, c, turnLeft)
	for y := max(0, lo+1); y < min(hi, len(g)); y++ {
		g.put(lane, y, c, '│')
	}
	g.put(lane, right, c, turnRight)
	for x := lane + 1; x < bridgeWidth-1; x++ {
		g.put(x, right, c, '─')
	}
}

func drawBand(t theme.Theme, row [bridgeWidth]stroke) string {
	var out strings.Builder
	for i := 0; i < len(row); {
		c := row[i]
		j := i + 1
		for j < len(row) && row[j] == c {
			j++
		}
		n := j - i
		style := lipgloss.NewStyle()
		mark := c.mark
		switch mark {
		case 0:
			mark = ' '
		case ' ':
			style = t.Line(theme.CursorNone, c.change)
			if t.Palette() == theme.NoColor {
				mark = '─'
			}
		default:
			style = style.Foreground(t.Connector(c.change))
		}
		style = t.Underlined(style, c.underline)
		text := strings.Repeat(string(mark), n)
		if c.mark != 0 {
			text = style.Render(text)
		}
		out.WriteString(text)
		i = j
	}
	return out.String()
}
