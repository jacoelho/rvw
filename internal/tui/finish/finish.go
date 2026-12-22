// Package finish draws the screen that ends a review: its summary, every comment and the buttons.
package finish

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// Focus is the part of the screen that has the keys.
type Focus uint8

// The parts, in the order of Next.
const (
	Summary Focus = iota
	Comments
	Buttons
)

// Button is one of the buttons.
type Button uint8

// The buttons, in the order of Next.
const (
	Discard Button = iota
	Copy
	CopyAndSend
	Send
)

var labels = [...]string{Discard: "Discard review", Copy: "Copy", CopyAndSend: "Copy and send", Send: "Send review"}

const (
	// each is the rows of a comment.
	each = 2
	// roomy is the height from which the parts have space between them.
	roomy = 16
	// leastSummary is the fewest rows for a summary box: its edges and one line.
	leastSummary = 3
)

// Parts are what the owner of the screen draws in it.
type Parts struct {
	// Summary and Editor are drawn boxes. An empty Editor leaves its place to the comments.
	Summary, Editor string
	// Note is the line above the buttons.
	Note string
}

// Earlier is a comment of an earlier review that belongs to no changed file. It can only be read.
type Earlier struct{ Title, Text string }

// Model is the state of the screen. The zero Model has the focus on the summary.
type Model struct {
	all, shown []reviewapi.Comment
	earlier    []Earlier
	cursor     int
	top        int
	width      int
	height     int
	focus      Focus
	button     Button
	agentOnly  bool
	noSummary  bool // the summary cannot have the focus
}

// Focus returns the part that has the keys.
func (m *Model) Focus() Focus { return m.focus }

// Button returns the button that has the focus when the buttons have it.
func (m *Model) Button() Button { return m.button }

// Next moves the focus to the next part or button, and from the last button to the first part.
func (m *Model) Next() {
	switch {
	case m.focus == Buttons && m.button < Send:
		m.button++
	case m.focus == Buttons:
		m.focusSummary()
	default:
		m.focus++
		m.button = Discard
	}
	m.scroll()
}

// AllowSummary says whether the summary can have the focus. Without it, the comments have the focus instead.
func (m *Model) AllowSummary(allowed bool) {
	m.noSummary = !allowed
	if m.focus == Summary {
		m.focusSummary()
	}
	m.scroll()
}

func (m *Model) focusSummary() {
	m.focus = Summary
	if m.noSummary {
		m.focus = Comments
	}
}

// SetComments replaces the comments. The cursor stays on its comment, or on its row when that is gone.
// Model keeps comments, so the caller must not change them.
func (m *Model) SetComments(comments []reviewapi.Comment) {
	m.all = comments
	m.filter()
}

// SetEarlier replaces the earlier comments, which stand below the others.
func (m *Model) SetEarlier(list []Earlier) {
	m.earlier = list
	m.Move(0)
}

func (m *Model) count() int { return len(m.shown) + len(m.earlier) }

// ToggleAgentOnly shows only the agent's comments, or all again.
func (m *Model) ToggleAgentOnly() {
	m.agentOnly = !m.agentOnly
	m.filter()
}

func (m *Model) filter() {
	was, _ := m.Comment()
	m.shown = m.all
	if m.agentOnly {
		m.shown = slices.DeleteFunc(slices.Clone(m.all), func(c reviewapi.Comment) bool { return c.Author != reviewapi.Agent })
	}
	m.Select(was.ID)
}

// Select moves the cursor to a comment, if it is shown.
func (m *Model) Select(id string) {
	if i := slices.IndexFunc(m.shown, func(c reviewapi.Comment) bool { return c.ID == id }); i >= 0 {
		m.cursor = i
	}
	m.Move(0)
}

// Shown returns the comments that the filter leaves.
func (m *Model) Shown() []reviewapi.Comment { return m.shown }

// Comment returns the comment at the cursor. It returns false on an earlier one.
func (m *Model) Comment() (reviewapi.Comment, bool) {
	if m.cursor >= len(m.shown) {
		return reviewapi.Comment{}, false
	}
	return m.shown[m.cursor], true
}

// Move moves the cursor by n comments.
func (m *Model) Move(n int) {
	m.cursor = rows.Clamp(m.cursor+n, m.count())
	m.scroll()
}

// Page moves the cursor by n pages.
func (m *Model) Page(n int) { m.Move(n * max(1, m.listHeight()/each-1)) }

// Home moves the cursor to the first comment.
func (m *Model) Home() { m.Move(-m.count()) }

// End moves the cursor to the last comment.
func (m *Model) End() { m.Move(m.count()) }

func (m *Model) scroll() { m.top = rows.Scroll(m.top, m.cursor, m.listHeight()/each, m.count()) }

// Click moves the focus to the part at the cell x, y of the view, whose summary takes that many rows, and the
// cursor to the comment there. It returns true on a button, which then has the focus.
func (m *Model) Click(x, y, summary int) bool {
	buttons := m.buttonRows()
	if row := y - m.height + len(buttons); 0 <= row && row < len(buttons) {
		for _, b := range buttons[row] {
			if from, to := m.buttonAt(buttons[row], b); from <= x && x < to {
				m.focus, m.button = Buttons, b
				m.scroll()
				return true
			}
		}
		return false
	}
	line := y - summary - m.Space() - 1
	switch {
	case y < summary:
		m.focusSummary()
	case 0 <= line && line < m.listHeight()/each*each && m.top+line/each < m.count():
		m.focus, m.cursor = Comments, m.top+line/each
	}
	m.scroll()
	return false
}

// Resize sets the cells and lines that View draws.
func (m *Model) Resize(width, height int) {
	m.width, m.height = width, height
	m.scroll()
}

// SummaryHeight returns the most rows for the summary's box, or 0 when only its first line has room.
func (m *Model) SummaryHeight() int {
	switch rest := m.height - m.footer() - 1; {
	case m.height >= roomy:
		return m.height / 3
	case m.focus == Summary:
		return max(leastSummary, rest)
	}
	return 0
}

// EditorHeight returns the most rows for the editor's box.
func (m *Model) EditorHeight() int { return max(leastSummary, m.listHeight()+1) }

// listHeight is the rows left for comments when the summary has all of its rows.
func (m *Model) listHeight() int {
	used := m.footer() + 1 + max(1, m.SummaryHeight())
	used += 2 * m.Space()
	return max(0, m.height-used)
}

func (m *Model) footer() int { return 1 + len(m.buttonRows()) }

func (m *Model) buttonRows() [][]Button {
	all := []Button{Discard, Copy, CopyAndSend, Send}
	need := 2 * len(all)
	for _, l := range labels {
		need += len(l) + 1
	}
	if need <= m.width {
		return [][]Button{all}
	}
	return [][]Button{all[:2], all[2:]}
}

// Space returns the empty rows below the summary.
func (m *Model) Space() int {
	if m.height >= roomy {
		return 1
	}
	return 0
}

// View draws the screen in the size of the last Resize. Every line is as wide as the screen.
func (m *Model) View(t theme.Theme, p Parts) string {
	out := strings.Split(p.Summary, "\n")
	bottom := []string{t.Quiet.Render(t.Meter.Fit(p.Note, m.width))}
	for _, row := range m.buttonRows() {
		bottom = append(bottom, m.drawButtons(t, row))
	}
	for range m.Space() {
		out = append(out, strings.Repeat(" ", m.width))
	}
	if p.Editor != "" {
		out = append(out, strings.Split(p.Editor, "\n")...)
	} else {
		out = append(out, m.heading(t))
		out = append(out, m.list(t, m.height-len(out)-len(bottom))...)
	}
	out = rows.Fill(out, m.width, m.height-len(bottom))
	out = append(out[:max(0, m.height-len(bottom))], bottom...)
	return strings.Join(out, "\n")
}

func (m *Model) heading(t theme.Theme) string {
	left, right := fmt.Sprintf("Comments  %d", len(m.shown)), "show: all"
	if m.agentOnly {
		right = "show: agent only"
	}
	style := t.Text
	if m.focus == Comments {
		style = t.Strong
	}
	return style.Render(t.Meter.Fit(left, max(0, m.width-len(right)))) + t.Quiet.Render(t.Meter.Fit(right, min(len(right), m.width)))
}

func (m *Model) list(t theme.Theme, height int) []string {
	if m.count() == 0 && height > 0 {
		return []string{t.Quiet.Render(t.Meter.Fit("  None.", m.width))}
	}
	var out []string
	for i := m.top; i < m.count() && len(out)+each <= height; i++ {
		cursor := theme.CursorNone
		if i == m.cursor {
			cursor = theme.CursorResting
			if m.focus == Comments {
				cursor = theme.CursorActive
			}
		}
		title, body := m.texts(t, i)
		body, _, more := strings.Cut(body, "\n")
		if more {
			body += " …"
		}
		out = append(out,
			t.Row(cursor, t.Text).Render(t.Meter.Fit(cursor.Sign()+" "+title, m.width)),
			t.Row(cursor, t.Quiet).Render(t.Meter.Fit("        "+body, m.width)))
	}
	return out
}

// texts returns the title and the body of a row.
func (m *Model) texts(t theme.Theme, i int) (title, body string) {
	if i >= len(m.shown) {
		e := m.earlier[i-len(m.shown)]
		const from = "Earlier review, read-only  "
		return from + t.Meter.CutStart(e.Title, m.width-2-len(from)), e.Text
	}
	c := &m.shown[i]
	author := "You"
	if c.Author == reviewapi.Agent {
		author = "Agent"
	}
	const authors = 6
	return t.Meter.Fit(author, authors) + t.Meter.CutStart(place(c), m.width-2-authors), c.Body
}

// place names what a comment is about.
func place(c *reviewapi.Comment) string {
	at := c.Target
	side := ""
	if at.Side == reviewapi.Old {
		side = " (old)"
	}
	switch at.Kind {
	case reviewapi.TargetReview:
		return "the review"
	case reviewapi.TargetLine:
		return fmt.Sprintf("%s:%d%s", at.Path, at.Line, side)
	case reviewapi.TargetRange:
		return fmt.Sprintf("%s:%d-%d%s", at.Path, at.Start, at.End, side)
	case reviewapi.TargetFile:
	}
	return at.Path
}

// drawButtons draws a row of buttons: discarding at the left, the others at the right.
func (m *Model) drawButtons(t theme.Theme, row []Button) string {
	var out strings.Builder
	used := 0
	for _, b := range row {
		cursor, style := theme.CursorNone, t.Text
		if b == Send {
			style = t.Strong
		}
		if m.focus == Buttons && b == m.button {
			cursor = theme.CursorActive
		}
		from, to := m.buttonAt(row, b)
		out.WriteString(strings.Repeat(" ", max(0, from-used)))
		out.WriteString(t.Row(cursor, style).Render(cursor.Sign() + " " + labels[b]))
		used = to
	}
	return out.String() + strings.Repeat(" ", max(0, m.width-used))
}

// buttonAt returns the cells of a button in its row: the first and the one after the last.
func (m *Model) buttonAt(row []Button, b Button) (from, to int) {
	size := func(b Button) int { return len(labels[b]) + 2 }
	if b == Discard {
		return 0, size(b)
	}
	from = m.width
	for _, other := range row {
		if other >= b {
			from -= size(other) + 1
		}
	}
	return from, from + size(b)
}
