// Package palette is the search window of the terminal UI: one line of text that asks for files, for a line of a
// file or for text in the changed files, and the results. It says what to ask for; the caller asks.
package palette

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/lineedit"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// Ask is what the text needs from the server.
type Ask uint8

// The requests: none, the files that match a path, and the lines that hold a text.
const (
	AskNothing Ask = iota
	AskFiles
	AskContent
)

// Target is where a result leads to: a file, and a line of it unless Line is 0.
type Target struct {
	File, Line int
	Old        bool
}

type kind uint8

const (
	kindFiles kind = iota
	kindFileLine
	kindLine // of the shown file
	kindContent
)

type query struct {
	text string
	kind kind
	line int
}

type row struct {
	match  *reviewapi.SearchMatch // nil for a file
	ranges [][2]int               // the matched parts of the file's path
	file   int
	old    bool // ranges are of the old path
}

// Model is the window.
type Model struct { //nolint:govet // fieldalignment: grouped by what the fields are about; there is one
	files  []reviewapi.File
	limits reviewapi.SearchLimits
	shown  int // the file that :N is about, or a negative number

	input   *lineedit.Model
	query   query
	status  string
	waiting bool // for the reply to query
	first   bool // Choose came before the reply, which then opens its first file

	rows          []row
	cursor        int
	list          rows.Window
	width, height int
	note          []string // the status, in lines
}

// New returns the window for the changed files. Shown is the index of the shown file, or negative.
func New(files []reviewapi.File, shown int, limits reviewapi.SearchLimits) *Model {
	return &Model{files: files, shown: shown, limits: limits, input: lineedit.New(), waiting: true}
}

var (
	shownLine = regexp.MustCompile(`^:([1-9]\d*)$`)
	fileLine  = regexp.MustCompile(`^(.+):([1-9]\d*)$`)
)

func parse(text string) query {
	if rest, ok := strings.CutPrefix(text, "#"); ok {
		return query{kind: kindContent, text: rest}
	}
	if g := shownLine.FindStringSubmatch(text); g != nil {
		if n, err := strconv.Atoi(g[1]); err == nil {
			return query{kind: kindLine, line: n}
		}
	}
	if g := fileLine.FindStringSubmatch(text); g != nil {
		if n, err := strconv.Atoi(g[2]); err == nil {
			return query{kind: kindFileLine, text: g[1], line: n}
		}
	}
	return query{kind: kindFiles, text: text}
}

// Update edits the text with a key or a paste. It reports whether Request is another one now.
func (m *Model) Update(msg tea.Msg) bool {
	if !m.input.Update(msg) {
		return false
	}
	m.query = parse(m.input.Text())
	m.status, m.first, m.cursor = "", false, 0
	ask, _ := m.Request()
	m.waiting = ask != AskNothing
	// Files stay shown until the next ones come, so that typing does not flash an empty list.
	if ask != AskFiles || len(m.rows) > 0 && m.rows[0].match != nil {
		m.rows = nil
	}
	switch m.query.kind {
	case kindLine:
		m.status = "No file is shown"
		if m.shown >= 0 {
			m.status = m.files[m.shown].Path()
		}
	case kindContent:
		switch {
		case utf8.RuneCountInString(m.query.text) < m.limits.MinChars:
			m.status = fmt.Sprintf("Type at least %d characters", m.limits.MinChars)
		case ask == AskNothing:
			m.status = fmt.Sprintf("Search text is longer than %d bytes", m.limits.MaxBytes)
		default:
			m.status = "Searching…"
		}
	case kindFiles, kindFileLine:
	}
	return true
}

// Text returns the text as the user wrote it.
func (m *Model) Text() string { return m.input.Text() }

// Request returns what to ask the server for, and the path or the text to ask with.
func (m *Model) Request() (Ask, string) {
	q := m.query
	switch q.kind {
	case kindFiles, kindFileLine:
		return AskFiles, q.text
	case kindContent:
		if utf8.RuneCountInString(q.text) >= m.limits.MinChars && int64(len(q.text)) <= m.limits.MaxBytes {
			return AskContent, q.text
		}
	case kindLine:
	}
	return AskNothing, ""
}

// ShowFiles shows the reply to AskFiles. When the human chose before it came, it returns the first file.
func (m *Model) ShowFiles(files []reviewapi.RankedFile) (Target, bool) {
	list := make([]row, len(files))
	for i, f := range files {
		list[i] = row{file: f.File, ranges: f.Ranges, old: f.Old}
	}
	status := ""
	if len(list) == 0 {
		status = "No matching files"
	}
	first := m.first
	m.show(list, status)
	if first {
		return m.Choose()
	}
	return Target{}, false
}

// ShowMatches shows the reply to AskContent.
func (m *Model) ShowMatches(found reviewapi.SearchResult) {
	list := make([]row, len(found.Matches))
	for i := range found.Matches {
		list[i] = row{file: found.Matches[i].File, match: &found.Matches[i]}
	}
	status := fmt.Sprintf("%d matches", len(list))
	if len(list) == 1 {
		status = "1 match"
	}
	if found.Truncated {
		status += ". Search stopped early; some files may not be listed"
	}
	m.show(list, status)
}

// Fail shows why a reply did not come.
func (m *Model) Fail(reason string) { m.show(nil, reason) }

func (m *Model) show(list []row, status string) {
	m.rows, m.status, m.cursor, m.waiting, m.first = list, status, 0, false, false
}

// Choose returns where the result at the cursor leads to, and false when there is none yet.
func (m *Model) Choose() (Target, bool) {
	if m.waiting {
		m.first = m.query.kind == kindFiles || m.query.kind == kindFileLine
		return Target{}, false
	}
	if m.query.kind == kindLine {
		if m.shown < 0 {
			return Target{}, false
		}
		return m.lineOf(m.shown), true
	}
	if m.cursor >= len(m.rows) {
		return Target{}, false
	}
	r := m.rows[m.cursor]
	if r.match != nil {
		return Target{File: r.file, Line: r.match.Line, Old: r.match.Side == reviewapi.Old}, true
	}
	return m.lineOf(r.file), true
}

// lineOf returns the line asked for of a file. A deleted file has only lines before the change.
func (m *Model) lineOf(file int) Target {
	return Target{File: file, Line: m.query.line, Old: m.query.line > 0 && m.files[file].Status == reviewapi.FileDeleted}
}

// Move moves the cursor by n results.
func (m *Model) Move(n int) { m.cursor = rows.Clamp(m.cursor+n, len(m.rows)) }

// Click moves the cursor to the result on a line of the view. It returns false when there is none.
func (m *Model) Click(line int) bool {
	i, ok := m.list.At(line - m.head())
	if ok {
		m.cursor = i
	}
	return ok
}

// Resize sets the cells and lines that View draws.
func (m *Model) Resize(meter cells.Meter, width, height int) {
	m.width, m.height, m.note = width, height, nil
	if m.status != "" {
		m.note = meter.Wrap(m.status, width)
	}
	m.list.Follow(m.cursor, max(0, height-m.head()), len(m.rows))
}

// head is the lines above the results: the text, what it asks for, and the status.
func (m *Model) head() int { return 2 + len(m.note) }

const prompt = "> "

// Cursor returns the cell of the view where the next character goes.
func (m *Model) Cursor(meter cells.Meter) (x, y int) {
	return len(prompt) + m.input.Cursor(meter, max(1, m.width-len(prompt))), 0
}

// View draws the window in the size of the last Resize. Every line is as wide as the window.
func (m *Model) View(t theme.Theme) string {
	quiet := func(text string) string { return t.Quiet.Render(t.Meter.Fit(text, m.width)) }
	out := []string{
		t.Focus.Render(prompt) + m.input.View(t, max(1, m.width-len(prompt)), "Files, path:line, :line or #text"),
		t.Strong.Render(t.Meter.Fit(m.asks()+m.part(), m.width)),
	}
	for _, text := range m.note {
		out = append(out, quiet(text))
	}
	from, to := m.list.Rows()
	for i := from; i < to; i++ {
		cursor := theme.CursorNone
		if i == m.cursor {
			cursor = theme.CursorActive
		}
		out = append(out, m.draw(t, &m.rows[i], cursor))
	}
	out = rows.Fill(out, m.width, m.height)
	return strings.Join(out[:min(len(out), max(0, m.height))], "\n")
}

// part says which results are shown when there are more.
func (m *Model) part() string {
	from, to := m.list.Rows()
	if to <= from || to-from >= len(m.rows) {
		return ""
	}
	return fmt.Sprintf("  %d-%d of %d", from+1, to, len(m.rows))
}

func (m *Model) asks() string {
	switch m.query.kind {
	case kindFileLine:
		return fmt.Sprintf("Go to line %d of a file", m.query.line)
	case kindLine:
		return fmt.Sprintf("Go to line %d of the shown file", m.query.line)
	case kindContent:
		return "Search file contents"
	case kindFiles:
	}
	return "Files"
}

func (m *Model) draw(t theme.Theme, r *row, cursor theme.Cursor) string {
	quiet, strong := t.Row(cursor, t.Quiet), t.Row(cursor, t.Strong)
	sign := cells.Run{Text: cursor.Sign() + " ", Style: quiet}
	f := m.files[r.file]
	if r.match == nil {
		var before, after [][2]int
		if r.old {
			before = r.ranges
		} else {
			after = r.ranges
		}
		name := marked(t, cursor, f.Path(), after)
		if long, room := t.Meter.LineWidth(f.Path()), m.width-2; f.Status != reviewapi.FileRenamed && room > 1 && long > room {
			sign.Text += "…"
			return t.Meter.Line([]cells.Run{sign}, 0, 3, quiet) + t.Meter.Line(name, long-room+1, room-1, quiet)
		}
		line := append([]cells.Run{sign}, name...)
		if f.Status == reviewapi.FileRenamed {
			line = append(line, cells.Run{Text: " ← ", Style: quiet})
			line = append(line, marked(t, cursor, f.OldPath, before)...)
		}
		return t.Meter.Line(line, 0, m.width, quiet)
	}
	at := fmt.Sprintf("%s:%d", f.Path(), r.match.Line)
	before := r.match.Before
	if r.match.CutStart {
		before = "…" + before
	} else {
		before = strings.TrimLeft(before, " \t")
	}
	after := r.match.After
	if r.match.CutEnd {
		after += "…"
	}
	at = t.Meter.CutStart(at, m.width/2)
	line, width := []cells.Run{
		sign, {Text: at + "  ", Style: t.Row(cursor, t.Text)},
		{Text: before, Style: quiet}, {Text: r.match.Match, Style: strong}, {Text: after, Style: quiet},
	}, 0
	for _, run := range line {
		width += t.Meter.LineWidth(run.Text)
	}
	if width > m.width && m.width > 0 {
		return t.Meter.Line(line, 0, m.width-1, quiet) + quiet.Render("…")
	}
	return t.Meter.Line(line, 0, m.width, quiet)
}

// marked cuts a path where its matched parts, in UTF-16 offsets, begin and end.
func marked(t theme.Theme, cursor theme.Cursor, text string, parts [][2]int) []cells.Run {
	plain, strong := t.Row(cursor, t.Text), t.Row(cursor, t.Strong)
	ranges := make([]worddiff.Range, len(parts))
	for i, p := range parts {
		ranges[i] = p
	}
	var out []cells.Run
	at := 0
	for _, b := range worddiff.Bytes(text, ranges) {
		out = append(out, cells.Run{Text: text[at:b[0]], Style: plain}, cells.Run{Text: text[b[0]:b[1]], Style: strong})
		at = b[1]
	}
	return append(out, cells.Run{Text: text[at:], Style: plain})
}
