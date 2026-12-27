package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// definitionsAt is what the names of a line mean, and what the windows about them show.
type definitionsAt struct {
	found  reviewapi.Definitions
	path   string
	failed string // why there is no code
	code   []reviewapi.Line

	name            int // the row of the list, and the name that the code is about
	place           int // among those of the definition, or of the implementations
	top, left       int
	side            diffview.Side
	implementations bool // rather than the definition
}

// codeWidth is the most cells inside the border of the window with code.
const codeWidth = 120

func apiSide(s diffview.Side) reviewapi.Side {
	if s == diffview.Old {
		return reviewapi.Old
	}
	return reviewapi.New
}

func (m *root) actInDefinitions(a action) tea.Cmd {
	d := &m.definitions
	switch a {
	case actDefinitions:
		return m.openDefinitions()
	case actOpenName:
		if d.name < len(d.found.Names) {
			return m.openName()
		}
	case actOtherPlaces:
		d.implementations, d.place = !d.implementations, 0
		return m.showPlace()
	case actNextPlace, actPreviousPlace:
		step := 1
		if a == actPreviousPlace {
			step = -1
		}
		d.place = rows.Clamp(d.place+step, len(m.places()))
		return m.showPlace()
	case actOpenPlace:
		if place, ok := m.placeShown(); ok {
			if file := m.changedAt(place.Path); file != none {
				m.closeDialog()
				return m.openAt(file, diffview.Lines{Start: place.Line, End: place.Line, Side: d.side})
			}
		}
	default:
	}
	return nil
}

func (m *root) openDefinitions() tea.Cmd {
	at, ok := m.diff.Line()
	switch {
	case m.shown == none || !ok:
		m.flash = "Put the cursor on a line of code to see what its names mean."
		return nil
	case at.Side == diffview.Old && m.file.Scope == reviewapi.ScopeSince:
		m.flash = "Show all changes with a first: this old line is from the version you viewed before."
		return nil
	}
	m.dialog, m.definitions = dialogDefinitions, definitionsAt{side: at.Side}
	ctx, request := m.definitionsRead.begin(m.reads)
	g, file := m.generation, m.shown
	return func() tea.Msg {
		found, err := g.Definitions(ctx, file, apiSide(at.Side), at.End)
		return definitionsLoaded{err: err, found: found, request: request}
	}
}

func (m *root) readInDefinitions(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case definitionsLoaded:
		return m.definitionsLoaded(msg)
	case codeLoaded:
		return m.codeLoaded(msg)
	}
	return nil
}

func (m *root) definitionsLoaded(msg definitionsLoaded) tea.Cmd {
	if !m.definitionsRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		m.definitions.found.Unavailable = "The definitions could not be read: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	m.definitions.found = msg.found
	if len(msg.found.Names) == 1 {
		return m.openName()
	}
	return nil
}

func (m *root) openName() tea.Cmd {
	m.dialog = dialogCode
	m.definitions.implementations, m.definitions.place = false, 0
	return m.showPlace()
}

// places returns where the name is defined or implemented, as the window shows.
func (m *root) places() []reviewapi.Place {
	name := &m.definitions.found.Names[m.definitions.name]
	if m.definitions.implementations {
		return name.Implementations
	}
	return name.Definitions
}

func (m *root) placeShown() (reviewapi.Place, bool) {
	places := m.places()
	if m.definitions.place >= len(places) {
		return reviewapi.Place{}, false
	}
	return places[m.definitions.place], true
}

// changedAt returns the changed file that has a path on the side of the definitions, or none.
func (m *root) changedAt(path string) int {
	return slices.IndexFunc(m.session.Files, func(f reviewapi.File) bool {
		if m.definitions.side == diffview.Old {
			return f.OldPath == path
		}
		return f.NewPath == path
	})
}

// showPlace scrolls to the place, and loads its file unless that is there.
func (m *root) showPlace() tea.Cmd {
	d := &m.definitions
	m.definitionsRead.stop()
	d.top, d.left = 0, 0
	place, ok := m.placeShown()
	if !ok {
		return nil
	}
	if place.Path == d.path && d.code != nil {
		m.centre()
		return nil
	}
	d.path, d.code, d.failed = place.Path, nil, ""
	ctx, request := m.definitionsRead.begin(m.reads)
	g, side := m.generation, apiSide(d.side)
	return func() tea.Msg {
		code, err := g.Code(ctx, side, place.Path)
		return codeLoaded{err: err, lines: code.Lines, request: request}
	}
}

func (m *root) codeLoaded(msg codeLoaded) tea.Cmd {
	if !m.definitionsRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		m.definitions.failed = "This file could not be read: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	m.definitions.code = msg.lines
	m.centre()
	return nil
}

// centre puts the line of the place in the upper part of the window, where the code after it shows too.
func (m *root) centre() {
	if place, ok := m.placeShown(); ok {
		m.definitions.top = 0
		m.scrollCode(place.Line - 1 - m.dialogHeight()/3)
	}
}

// hasInDefinitions returns what the open window can act on. Outside the windows about names it returns
// everything, for the window that lists the keys.
func (m *root) hasInDefinitions() content {
	switch m.dialog {
	case dialogDefinitions:
		if len(m.definitions.found.Names) == 0 {
			return 0
		}
		return hasNames
	case dialogCode:
		var has content
		if len(m.places()) > 1 {
			has |= hasOtherPlaces
		}
		if place, ok := m.placeShown(); ok && m.changedAt(place.Path) != none {
			has |= hasChangedPlace
		}
		return has
	default:
		return hasNames | hasOtherPlaces | hasChangedPlace
	}
}

func (m *root) codeCells() int { return min(codeWidth, m.width-4) }

// proseOfCode returns the text that the window shows in the place of code, or nil for code.
func (m *root) proseOfCode() []string {
	d := &m.definitions
	name := &d.found.Names[d.name]
	var say string
	switch _, ok := m.placeShown(); {
	case !ok && d.implementations && name.NoImplementations != "":
		say = "No implementations: " + name.NoImplementations
	case !ok && d.implementations:
		say = strings.TrimSpace("The language server gives none in the reviewed files. " + d.found.Problem)
	case !ok:
		say = strings.TrimSpace(strings.TrimSpace("No definition in the reviewed files. "+d.found.Problem) + "\n\nThe language server says:\n\n" + name.About)
	case d.failed != "":
		say = d.failed
	case d.code == nil:
		say = loadingText
	default:
		return nil
	}
	return m.theme.Meter.Wrap(say, m.codeCells())
}

func (m *root) scrollCode(n int) {
	d := &m.definitions
	count := len(d.code)
	if prose := m.proseOfCode(); prose != nil {
		count = len(prose)
	}
	d.top = max(0, min(d.top+n, count-m.dialogHeight()))
}

func (m *root) codeSideways(step int) {
	widest := 0
	for _, l := range m.definitions.code {
		widest = max(widest, m.theme.Meter.LineWidth(l.Text))
	}
	m.definitions.left = max(0, min(m.definitions.left+step, widest-1))
}

func (m *root) codeTitle() string {
	d := &m.definitions
	title := "Definition"
	if d.implementations {
		title = "Implements / implemented by"
	}
	name := &d.found.Names[d.name]
	title = name.Name + "  " + title
	if n := len(m.places()); n > 1 {
		title += fmt.Sprintf("  %d of %d", d.place+1, n)
	}
	if d.implementations && name.Omitted > 0 {
		title += fmt.Sprintf(", %d more omitted", name.Omitted)
	}
	place, ok := m.placeShown()
	if !ok {
		return title
	}
	if d.implementations && d.found.Problem != "" {
		title += ", may be incomplete"
	}
	where, unchanged := fmt.Sprintf("%s:%d", place.Path, place.Line), "  unchanged file"
	room := m.codeCells() - 4 - m.theme.Meter.Width(title)
	if m.changedAt(place.Path) != none || m.theme.Meter.Width(where+unchanged) > room {
		unchanged = ""
	}
	return title + "  " + m.theme.Meter.CutStart(where, max(1, room)) + unchanged
}

func (m *root) codeBox(screen string) string {
	d, width, height := &m.definitions, m.codeCells(), m.dialogHeight()
	prose := m.proseOfCode()
	lines := make([]string, 0, height)
	if prose != nil {
		for _, l := range prose[min(d.top, len(prose)):min(len(prose), d.top+height)] {
			lines = append(lines, m.theme.Meter.Fit(l, width))
		}
		return m.box(screen, m.codeTitle(), lines, width)
	}
	place, _ := m.placeShown()
	numbers := len(fmt.Sprint(len(d.code)))
	for _, l := range d.code[min(d.top, len(d.code)):min(len(d.code), d.top+height)] {
		cursor := theme.CursorNone
		if l.New == place.Line {
			cursor = theme.CursorActive
		}
		left := cursor.Sign() + theme.Number(l.New, numbers) + "  "
		room, end := width-m.theme.Meter.Width(left), ""
		if m.theme.Meter.LineWidth(l.Text) > d.left+room {
			room--
			end = m.theme.Row(cursor, m.theme.Quiet).Render("…")
		}
		lines = append(lines, m.theme.Gutter(cursor, theme.Unchanged).Render(left)+
			m.theme.Meter.Line(m.theme.Runs(cursor, theme.Unchanged, l.Text, l.Spans, nil), d.left, room, m.theme.Line(cursor, theme.Unchanged))+end)
	}
	return m.box(screen, m.codeTitle(), lines, width)
}

func (m *root) definitionsBox(screen string) string {
	d, width := &m.definitions, min(searchWidth, m.width-4)
	switch {
	case m.definitionsRead.waiting:
		return m.overlay(screen, "Definitions", m.theme.Meter.Wrap("Asking the language server. It may first have to load the project…", width))
	case d.found.Unavailable != "":
		return m.overlay(screen, "Definitions", m.theme.Meter.Wrap(d.found.Unavailable, width))
	}
	names, longest := d.found.Names, 0
	for i := range names {
		longest = max(longest, m.theme.Meter.Width(names[i].Name))
	}
	longest = min(longest, width/3)
	var lines []string
	top := rows.Scroll(0, d.name, m.dialogHeight(), len(names))
	for i := top; i < min(len(names), top+m.dialogHeight()); i++ {
		cursor := theme.CursorNone
		if i == d.name {
			cursor = theme.CursorActive
		}
		about := strings.Join(strings.Fields(names[i].About), " ")
		lines = append(lines, cursor.Sign()+" "+m.theme.Meter.Fit(names[i].Name, longest)+"  "+about)
	}
	return m.overlay(screen, fmt.Sprintf("Names on the line  %d", len(names)), lines)
}
