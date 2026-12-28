package ifaceview

import (
	"fmt"
	"strings"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// Title names the list that is shown.
func (m *Model) Title() string {
	title := "Changes  " + string(m.query.Filter)
	switch m.query.Filter {
	case reviewapi.FilterUnchecked:
		title = "Not checked"
	case reviewapi.FilterExcluded:
		title = "Excluded"
	case reviewapi.FilterMatches:
		title = "Agent's changes"
	case reviewapi.FilterAgent:
		title = m.agentTitle()
	case reviewapi.FilterAll:
		if m.loaded && len(m.seed) > 0 && m.seedOrder() {
			title = m.agentTitle()
		}
	case reviewapi.FilterBreaking:
	}
	if m.query.Package != "" {
		title += "  " + m.query.Package
	}
	return title
}

func (m *Model) agentTitle() string {
	return fmt.Sprintf("Agent's changes, %d breaking", len(m.agentBreaks))
}

// Total returns the number of rows in the list that is shown, and false while it is not known.
func (m *Model) Total() (int, bool) { return m.page.Total, m.loaded }

// Position returns the number of the row at the cursor, from 1, and false when there is none.
func (m *Model) Position() (int, bool) {
	_, ok := m.row()
	return m.at + 1, ok
}

// List draws the rows in width cells, with the cursor drawn as cursor.
func (m *Model) List(t theme.Theme, width int, cursor theme.Cursor) string {
	out := make([]string, 0, m.height)
	note := ""
	switch {
	case m.failed != "":
		note = " Not loaded"
	case !m.loaded:
		note = " Loading…"
	case m.page.Total == 0:
		note = " No matching changes"
	}
	if note != "" && m.height > 0 {
		out = append(out, t.Quiet.Render(t.Meter.Fit(note, width)))
	} else if m.loaded {
		out = m.list.AppendVisible(out, m.at-m.page.Offset, cursor, func(i int, mark theme.Cursor) string {
			return m.drawRow(t, &m.page.Rows[i], width, mark)
		})
	}
	return strings.Join(rows.Fill(out, width, m.height), "\n")
}

func (m *Model) drawRow(t theme.Theme, r *reviewapi.ReportRow, width int, cursor theme.Cursor) string {
	c := m.agents(r)
	style := t.Row(cursor, t.Text)
	left, right := cursor.Sign()+" "+sign(r, c)+" "+name(r, c), ""
	if breaking(r, c) {
		right = " breaking"
	}
	room := width - len(right)
	if room < 1 {
		return style.Render(t.Meter.Fit(left, width))
	}
	return style.Render(t.Meter.Fit(left, room)) + t.Row(cursor, t.Minus).Render(right)
}

func status(r *reviewapi.ReportRow, c *reviewapi.InterfaceChange) reviewapi.InterfaceStatus {
	if c != nil {
		return c.Status
	}
	return r.Status
}

func sign(r *reviewapi.ReportRow, c *reviewapi.InterfaceChange) string {
	switch status(r, c) {
	case reviewapi.InterfaceAdded:
		return "+"
	case reviewapi.InterfaceRemoved:
		return "-"
	case reviewapi.InterfaceModified:
		return "~"
	}
	return "!"
}

func name(r *reviewapi.ReportRow, c *reviewapi.InterfaceChange) string {
	switch {
	case c != nil:
		return c.Name
	case r.Kind == reviewapi.RowDiagnostic:
		return "package " + r.Package
	case r.Kind == reviewapi.RowUnchecked:
		return r.Subject
	case r.Kind == reviewapi.RowExcluded:
		return r.Reason
	}
	return r.Name
}

// Heading describes the row at the cursor in one line. It is empty without one.
func (m *Model) Heading() string {
	r, ok := m.row()
	if !ok {
		return ""
	}
	c := m.agents(r)
	about := make([]string, 0, 2)
	if s := status(r, c); s != "" {
		about = append(about, string(s))
	}
	switch {
	case r.Verdict == reviewapi.VerdictCompatible:
		about = append(about, "compatible by apidiff")
	case r.Verdict != "":
		about = append(about, string(r.Verdict))
	case c != nil && c.Impact != "":
		about = append(about, string(c.Impact)+" for the agent")
	}
	return name(r, c) + "  " + strings.Join(about, ", ")
}

// View draws the details in the size of the last Resize, with the cursor on the part that Open opens.
func (m *Model) View(t theme.Theme, cursor theme.Cursor) string {
	out := make([]string, 0, m.height)
	for i := m.top; i < min(len(m.lines), m.top+m.height); i++ {
		l := m.lines[i]
		at := theme.CursorNone
		if l.part >= 0 && l.part == m.part {
			at = cursor
		}
		out = append(out, m.drawLine(t, l, at))
	}
	return strings.Join(rows.Fill(out, m.width, m.height), "\n")
}

func (m *Model) drawLine(t theme.Theme, l line, cursor theme.Cursor) string {
	if l.role == roleCode {
		return m.drawCode(t, l.code, l.from)
	}
	style := t.Text
	if l.role == roleQuiet {
		style = t.Quiet
	}
	return t.Row(cursor, style).Render(t.Meter.Fit(cursor.Sign()+" "+l.text, m.width))
}

func (m *Model) drawCode(t theme.Theme, l *codeLine, from int) string {
	left := strings.Repeat(" ", m.codeLeft())
	if from == 0 {
		left = " " + theme.Number(l.old, m.numbers) + theme.Number(l.new, m.numbers) + " " + l.change.Sign() + " "
	}
	gutter := t.Gutter(theme.CursorNone, l.change)
	room := m.width - t.Meter.Width(left)
	if room <= 0 {
		return gutter.Render(t.Meter.Fit(left, m.width))
	}
	runs := t.Runs(theme.CursorNone, l.change, l.text, nil, l.words)
	return gutter.Render(left) + t.Meter.Line(runs, from, room, t.Line(theme.CursorNone, l.change))
}
