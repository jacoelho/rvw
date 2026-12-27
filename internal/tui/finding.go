package tui

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/lineedit"
	"github.com/jacoelho/rvw/internal/tui/palette"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// seek is where the cursor goes when a file has loaded. The zero seek is its first line.
type seek struct {
	id      string // of a comment
	at      diffview.Lines
	comment int  // the first comment, or the last one when negative
	quiet   bool // say nothing when the line is not there
}

// openAt shows a file with the cursor on a line, or on its first line for no line.
func (m *root) openAt(file int, at diffview.Lines) tea.Cmd {
	rows := m.reveal(file)
	m.view, m.focus = viewFiles, panelDiff
	m.diff.SetSide(at.Side)
	if at.Side == diffview.Old && m.scopeOf(file) == reviewapi.ScopeSince {
		// The old side of the changes since a review is the reviewed version, which has other lines.
		m.scope = reviewapi.ScopeAll
		cmd := m.loadFile(file)
		m.seek.at = at
		return tea.Batch(rows, cmd)
	}
	return tea.Batch(rows, m.seekTo(seek{at: at}))
}

// seekTo loads the file at the list's cursor, unless it is there already, and goes to a place in it.
func (m *root) seekTo(to seek) tea.Cmd {
	cmd := m.follow()
	if cmd == nil && m.shown == none && !m.fileRead.waiting && m.wanted != none {
		cmd = m.loadFile(m.wanted)
	}
	m.seek = to
	if cmd == nil && !m.fileRead.waiting {
		return m.arrive()
	}
	return cmd
}

// reveal moves the list's cursor to a file, and drops the filter when that hides it.
func (m *root) reveal(file int) tea.Cmd {
	if m.tree.Reveal(file) || m.filter == "" {
		return nil
	}
	cmd := m.clearFilter()
	m.tree.Reveal(file)
	return cmd
}

// arrive goes to what seek says in the file that has loaded.
func (m *root) arrive() tea.Cmd {
	to := m.seek
	m.seek = seek{}
	switch {
	case m.shown == none:
	case to.id != "":
		m.diff.GoToComment(to.id)
	case to.comment != 0:
		m.diff.EnterComments(to.comment)
		return m.allForOldComment()
	case to.at.Start > 0:
		reach, from, until := m.diff.GoTo(to.at)
		if reach == diffview.Unloaded {
			return m.loadContext(from, until, to.at)
		}
		if !to.quiet {
			m.missed(reach, to.at.Start)
		}
	}
	return nil
}

// allForOldComment shows all changes when the cursor is on a comment about old code among the changes since the
// last review, where the comment stands away from its line (REQ-RND-014).
func (m *root) allForOldComment() tea.Cmd {
	c, ok := m.diff.Comment()
	if !ok || c.Target.Side != reviewapi.Old || m.file.Scope != reviewapi.ScopeSince {
		return nil
	}
	m.scope = reviewapi.ScopeAll
	cmd := m.loadFile(m.shown)
	m.seek.id = c.ID
	return cmd
}

func (m *root) missed(reach diffview.Reach, line int) {
	why := "it is outside the lines this file shows"
	switch reach {
	case diffview.Reached:
		return
	case diffview.PastEnd:
		why = "the file has no such line"
	case diffview.Unloaded, diffview.Outside:
	}
	m.flash = fmt.Sprintf("Line %d is not shown: %s.", line, why)
}

func (m *root) contextLoaded(msg contextLoaded) tea.Cmd {
	if !m.contextRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		m.flash = "The lines could not be loaded: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	m.diff.AddContext(msg.lines)
	if msg.to.Start > 0 {
		reach, _, _ := m.diff.GoTo(msg.to)
		m.missed(reach, msg.to.Start)
	}
	return nil
}

// unfold shows what the row at the cursor of the diff stands for.
func (m *root) unfold() tea.Cmd {
	from, to := m.diff.Unfold()
	if from == 0 {
		return nil
	}
	return m.loadContext(from, to, diffview.Lines{})
}

// openFilter gives the keys to the filter in the title of the list.
func (m *root) openFilter() {
	m.view, m.focus = viewFiles, panelList
	m.filtering = lineedit.New()
	m.filtering.Update(tea.PasteMsg{Content: m.filter})
}

func (m *root) setFilter(text string) tea.Cmd {
	m.filter = text
	if text == "" {
		m.tree.SetRows(m.all)
		if m.unmatched != "" && m.wanted != none {
			m.tree.Reveal(m.wanted)
		}
	}
	return m.loadRows()
}

func (m *root) clearFilter() tea.Cmd {
	m.filtering = nil
	if m.filter == "" {
		return nil
	}
	return m.setFilter("")
}

func (m *root) rowsLoaded(msg arrangementLoaded) tea.Cmd {
	if !m.rowsRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		m.arrangement = 0 // the next status asks again
		return m.readFailed(msg.err)
	}
	m.arrangement = msg.arrangement.Version
	if msg.filter == "" {
		m.all = msg.arrangement.Rows
		m.tree.SetRows(m.all)
	} else {
		m.tree.ShowMatches(msg.arrangement.Rows)
	}
	m.unmatched = ""
	if len(msg.arrangement.Rows) == 0 {
		m.unmatched = msg.filter
	}
	return m.follow()
}

// filterSign stands before the filter in the title of the list.
const filterSign = " /"

func (m *root) filterRoom(width int) int { return max(1, width-len(filterSign)) }

// filterTitle draws the title of the list while a filter is set.
func (m *root) filterTitle(width int) string {
	room := m.filterRoom(width)
	text := m.theme.Text.Render(m.theme.Meter.Fit(m.filter, room))
	if m.filtering != nil {
		text = m.filtering.View(m.theme, room, "Filter files")
	}
	return m.titleStyle(panelList).Render(filterSign) + text + "\n" + m.rule(m.weight(panelList), "", width)
}

const (
	searchTitle = "Search"
	// searchWidth and searchHeight are the most cells and lines inside the border of the search window.
	searchWidth, searchHeight = 96, 20
)

func (m *root) searchSize() (width, height int) {
	return min(searchWidth, m.width-4), min(searchHeight, m.dialogHeight())
}

func (m *root) openSearch() tea.Cmd {
	m.dialog = dialogSearch
	m.search = palette.New(m.session.Files, m.wanted, m.session.Search)
	return m.find()
}

func (m *root) searchBox(screen string) string {
	width, _ := m.searchSize()
	return m.box(screen, searchTitle, strings.Split(m.search.View(m.theme), "\n"), width)
}

func (m *root) filesFound(msg filesFound) tea.Cmd {
	if !m.searchRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		return m.searchFailed(msg.err)
	}
	m.search.ShowFiles(msg.files)
	return nil
}

func (m *root) matchesFound(msg matchesFound) tea.Cmd {
	if !m.searchRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		return m.searchFailed(msg.err)
	}
	m.search.ShowMatches(msg.found)
	return nil
}

func (m *root) searchFailed(err error) tea.Cmd {
	why := "Search failed: "
	if refused, ok := errors.AsType[*reviewclient.RefusedError](err); ok {
		switch refused.Status {
		case http.StatusBadRequest:
			why = "Search text not accepted: "
		case http.StatusServiceUnavailable:
			why = "Search unavailable: "
		}
	}
	m.search.Fail(why + err.Error())
	return m.readFailed(err)
}

func (m *root) chooseFound() tea.Cmd {
	if to, ok := m.search.Choose(); ok {
		return m.openFound(to)
	}
	return nil
}

func (m *root) openFound(to palette.Target) tea.Cmd {
	m.closeDialog()
	at := diffview.Lines{Start: to.Line, End: to.Line}
	if to.Old {
		at.Side = diffview.Old
	}
	return m.openAt(to.File, at)
}

func (m *root) closeDialog() {
	m.dialog = dialogNone
	m.searchRead.stop()
	m.symbolsRead.stop()
	m.definitionsRead.stop()
}

// askQuit replaces the open dialog, whose late reply would otherwise replace the question.
func (m *root) askQuit() {
	m.closeDialog()
	m.dialog = dialogQuit
}

// symbolsAt is what the changed symbols window lists and where its cursor is.
type symbolsAt struct {
	list reviewapi.Symbols
	row  int
	old  bool // go to the lines before the change
}

const symbolsTitle = "Changed symbols"

func (m *root) openSymbols() tea.Cmd {
	if m.shown == none {
		m.flash = "Show a file to list its changed symbols."
		return nil
	}
	m.dialog, m.symbols = dialogSymbols, symbolsAt{}
	return m.loadSymbols()
}

func (m *root) symbolsLoaded(msg symbolsLoaded) tea.Cmd {
	if !m.symbolsRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		m.symbols.list.Unavailable = "The changed symbols could not be read: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	m.symbols.list = msg.symbols
	m.symbols.row = rows.Clamp(m.symbols.row, len(msg.symbols.Entries))
	return nil
}

// site returns the declaration on the side that the window shows, or on the only side that has it.
func (m *root) site(s *reviewapi.Symbol) (site *reviewapi.SymbolSite, side diffview.Side) {
	if m.symbols.old && s.Old != nil || s.New == nil {
		return s.Old, diffview.Old
	}
	return s.New, diffview.New
}

func (m *root) openSymbol() tea.Cmd {
	list := m.symbols.list.Entries
	if m.symbols.row >= len(list) {
		return nil
	}
	m.closeDialog()
	at, side := m.site(&list[m.symbols.row])
	if at == nil {
		return nil
	}
	return m.openAt(m.shown, diffview.Lines{Start: at.First, End: at.First, Side: side})
}

func (m *root) symbolsBox(screen string) string {
	s, width := &m.symbols.list, min(searchWidth, m.width-4)
	var lines []string
	say := func(text string) { lines = append(lines, m.theme.Meter.Wrap(text, width)...) }
	switch {
	case m.symbolsRead.waiting:
		say("Reading the declarations…")
	case s.Unavailable != "":
		say(s.Unavailable)
	case len(s.Entries) == 0:
		say("No changed declarations in this file. Imports and other top-level lines are not listed.")
	default:
		say("Edits include formatting and ignore build selection. Imports and other top-level lines are not listed.")
	}
	if s.Omitted > 0 {
		say(fmt.Sprintf("%d not listed: over the size limit of this list.", s.Omitted))
	}
	height := max(1, m.dialogHeight()-len(lines))
	top := rows.Scroll(0, m.symbols.row, height, len(s.Entries))
	for i := top; i < min(len(s.Entries), top+height); i++ {
		cursor := theme.CursorNone
		if i == m.symbols.row {
			cursor = theme.CursorActive
		}
		lines = append(lines, cursor.Sign()+" "+m.symbolText(&s.Entries[i]))
	}
	title := symbolsTitle
	if len(s.Entries) > 0 {
		title = fmt.Sprintf("%s  %d", symbolsTitle, len(s.Entries))
	}
	return m.overlay(screen, title, lines)
}

func (m *root) symbolText(s *reviewapi.Symbol) string {
	at, side := m.site(s)
	where := ""
	if at != nil {
		where = "  " + diffview.Lines{Start: at.Line, End: at.Line, Side: side}.String()
	}
	return s.Name + "  " + symbolChange(s) + where
}

// symbolChange says what changed. The side and line that follow it complete "only in".
func symbolChange(s *reviewapi.Symbol) string {
	if s.Old == nil || s.New == nil {
		return "only in"
	}
	return "changed"
}
