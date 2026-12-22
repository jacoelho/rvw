// Package filetree is the changed-file list of the terminal UI: its cursor, its collapsed groups and its
// drawing. It knows no keys and asks for nothing; the caller reads the file at the cursor.
package filetree

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// Facts is what the list shows about the files, by file index.
type Facts struct {
	Counts   map[int]reviewapi.FileCount
	Comments map[int]int // the number of comments
	Viewed   map[int]bool
	Files    []reviewapi.File
}

// Model is the list. The zero value is empty.
type Model struct {
	toggled map[string]bool // rows the user has folded or unfolded, by key
	rows    []reviewapi.ArrangementRow
	shown   []int // indexes into rows, without what a collapsed row contains
	cursor  int   // index into shown
	window  rows.Window
}

// SetRows replaces the rows. The cursor stays on its row, then on its file, and otherwise goes to the
// first file. Model keeps rows, so the caller must not change them.
func (m *Model) SetRows(list []reviewapi.ArrangementRow) {
	was, had := m.row()
	file, hadFile := m.File()
	m.rows = list
	m.show()
	at := -1
	if had {
		at = m.find(func(r reviewapi.ArrangementRow) bool { return r.Key == was.Key })
	}
	if at < 0 && hadFile {
		at = m.find(func(r reviewapi.ArrangementRow) bool { return r.File != nil && *r.File == file })
	}
	if at < 0 {
		at = m.find(func(r reviewapi.ArrangementRow) bool { return r.File != nil })
	}
	m.cursor = max(0, at)
}

func (m *Model) find(match func(reviewapi.ArrangementRow) bool) int {
	return slices.IndexFunc(m.shown, func(i int) bool { return match(m.rows[i]) })
}

func (m *Model) show() {
	m.shown = m.shown[:0]
	for i := 0; i < len(m.rows); i++ {
		m.shown = append(m.shown, i)
		if m.collapsed(m.rows[i]) {
			depth := m.rows[i].Depth
			for i+1 < len(m.rows) && m.rows[i+1].Depth > depth {
				i++
			}
		}
	}
	m.cursor = rows.Clamp(m.cursor, len(m.shown))
}

func (m *Model) collapsed(r reviewapi.ArrangementRow) bool { return r.Collapsed != m.toggled[r.Key] }

func (m *Model) row() (reviewapi.ArrangementRow, bool) {
	if len(m.shown) == 0 {
		return reviewapi.ArrangementRow{}, false
	}
	return m.rows[m.shown[m.cursor]], true
}

// File returns the file at the cursor, and false on a group or an empty list.
func (m *Model) File() (int, bool) {
	r, ok := m.row()
	if !ok || r.File == nil {
		return 0, false
	}
	return *r.File, true
}

// Move moves the cursor by n rows.
func (m *Model) Move(n int) { m.cursor = rows.Clamp(m.cursor+n, len(m.shown)) }

// Select moves the cursor to a file, and does nothing when no shown row has it.
func (m *Model) Select(file int) {
	if at := m.find(func(r reviewapi.ArrangementRow) bool { return r.File != nil && *r.File == file }); at >= 0 {
		m.cursor = at
	}
}

// Reveal moves the cursor to a file and expands the groups around it. It returns false, and stays, when no
// row has the file.
func (m *Model) Reveal(file int) bool {
	at := slices.IndexFunc(m.rows, func(r reviewapi.ArrangementRow) bool { return r.File != nil && *r.File == file })
	if at < 0 {
		return false
	}
	m.expandAbove(at)
	m.cursor = slices.Index(m.shown, at)
	return true
}

// Sort puts files in the order of the list. Files without a row come last.
func (m *Model) Sort(files []int) {
	rank := make(map[int]int, len(m.rows))
	for i, r := range m.rows {
		if r.File != nil {
			rank[*r.File] = i - len(m.rows)
		}
	}
	slices.SortStableFunc(files, func(a, b int) int { return cmp.Or(cmp.Compare(rank[a], rank[b]), cmp.Compare(a, b)) })
}

// Page moves the cursor by n windows.
func (m *Model) Page(n int) { m.Move(n * max(1, m.window.Height()-1)) }

// Home moves the cursor to the first row.
func (m *Model) Home() { m.cursor = 0 }

// End moves the cursor to the last row.
func (m *Model) End() { m.cursor = rows.Clamp(len(m.shown), len(m.shown)) }

// MoveFile moves the cursor to the next shown file, or to the previous one when step is negative. It
// stays when there is none.
func (m *Model) MoveFile(step int) {
	for i := m.cursor + step; 0 <= i && i < len(m.shown); i += step {
		if m.rows[m.shown[i]].File != nil {
			m.cursor = i
			return
		}
	}
}

// MoveToFile moves the cursor to the next file that want accepts, or to the previous one when step is
// negative, and expands the groups around it. It returns false, and stays, when there is none.
func (m *Model) MoveToFile(step int, want func(file int) bool) bool {
	if len(m.shown) == 0 {
		return false
	}
	for i := m.shown[m.cursor] + step; 0 <= i && i < len(m.rows); i += step {
		if f := m.rows[i].File; f != nil && want(*f) {
			m.expandAbove(i)
			m.cursor = slices.Index(m.shown, i)
			return true
		}
	}
	return false
}

func (m *Model) expandAbove(i int) {
	depth := m.rows[i].Depth
	for ; i >= 0 && depth > 0; i-- {
		if r := m.rows[i]; r.Depth < depth {
			depth = r.Depth
			if m.collapsed(r) {
				m.toggle(r)
			}
		}
	}
	m.show()
}

func (m *Model) toggle(r reviewapi.ArrangementRow) {
	if m.toggled == nil {
		m.toggled = make(map[string]bool)
	}
	m.toggled[r.Key] = !m.toggled[r.Key]
}

// Fold collapses or expands the group at the cursor. It returns false when there is none.
func (m *Model) Fold() bool {
	r, ok := m.row()
	if !ok || r.File != nil || r.Kind == reviewapi.ArrangementOther {
		return false
	}
	m.toggle(r)
	m.show()
	return true
}

// Resize sets the number of lines that View draws and keeps the cursor among them, unless Scroll moved the
// list away from it.
func (m *Model) Resize(height int) { m.window.Follow(m.cursor, height, len(m.shown)) }

// Scroll moves the drawn part of the list by n rows, until the cursor moves.
func (m *Model) Scroll(n int) { m.window.Scroll(n) }

// Click moves the cursor to the row on a line of the view. It returns false when there is none.
func (m *Model) Click(line int) bool {
	row, ok := m.window.At(line)
	if ok {
		m.cursor = row
	}
	return ok
}

// View draws the list in width cells and the height of the last Resize, with its cursor drawn as cursor.
func (m *Model) View(t theme.Theme, f Facts, width int, cursor theme.Cursor) string {
	lines := make([]string, 0, m.window.Height())
	for i, to := m.window.Rows(); i < to; i++ {
		mark := theme.CursorNone
		if i == m.cursor {
			mark = cursor
		}
		lines = append(lines, m.line(t, f, m.shown[i], width, mark))
	}
	for len(lines) < m.window.Height() {
		lines = append(lines, strings.Repeat(" ", max(0, width)))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) line(t theme.Theme, f Facts, i, width int, cursor theme.Cursor) string {
	r := m.rows[i]
	var left, right string
	if r.File != nil {
		left, right = fileText(f, *r.File, r.Label)
	} else {
		fold := "▾ "
		switch {
		case r.Kind == reviewapi.ArrangementOther:
			fold = "  "
		case m.collapsed(r):
			fold = "▸ "
		}
		left = fold + r.Label
		if r.Count > 0 {
			right = fmt.Sprintf("%d/%d", m.viewedIn(f, i), r.Count)
		}
	}
	left = cursor.Sign() + strings.Repeat(" ", r.Depth) + left
	style := t.Row(cursor, t.Text)
	room := width - t.Meter.Width(right) - 1
	if right == "" || room < minLabel {
		return style.Render(t.Meter.Fit(left, width))
	}
	return style.Render(t.Meter.Fit(left, room)+" ") + Counts(t, right, cursor)
}

// Counts draws the text of CountText, or a group's progress, on a row with cursor.
func Counts(t theme.Theme, text string, cursor theme.Cursor) string {
	parts := strings.SplitAfter(text, " ")
	for i, part := range parts {
		style := t.Quiet
		switch part[0] {
		case '+':
			style = t.Plus
		case '-':
			style = t.Minus
		}
		parts[i] = t.Row(cursor, style).Render(part)
	}
	return strings.Join(parts, "")
}

// minLabel is the narrowest label worth showing beside the counts.
const minLabel = 12

func fileText(f Facts, file int, label string) (left, right string) {
	viewed := " "
	if f.Viewed[file] {
		viewed = theme.Viewed
	}
	left = " " + viewed + " " + string(f.Files[file].Status) + " " + label
	var parts []string
	if n := f.Comments[file]; n > 0 {
		parts = append(parts, fmt.Sprintf("%s%d", theme.Commented, n))
	}
	if c, ok := f.Counts[file]; ok {
		parts = append(parts, CountText(c))
	}
	return left, strings.Join(parts, " ")
}

// CountText is a file's line counts as the UI shows them.
func CountText(c reviewapi.FileCount) string {
	switch {
	case c.Binary:
		return "bin"
	case c.Added == 0 && c.Deleted == 0:
		return "0"
	case c.Deleted == 0:
		return fmt.Sprintf("+%d", c.Added)
	case c.Added == 0:
		return fmt.Sprintf("-%d", c.Deleted)
	}
	return fmt.Sprintf("+%d -%d", c.Added, c.Deleted)
}

// viewedIn counts the viewed files in row i, at any depth.
func (m *Model) viewedIn(f Facts, i int) int {
	n := 0
	for _, r := range m.rows[i+1:] {
		if r.Depth <= m.rows[i].Depth {
			break
		}
		if r.File != nil && f.Viewed[*r.File] {
			n++
		}
	}
	return n
}
