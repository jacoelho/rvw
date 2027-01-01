package tui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/filetree"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

const (
	minWidth, minHeight = 40, 10
	// twoPanels is the width from which the list and the diff are side by side.
	twoPanels = 100
	listWidth = 32
	// chrome is the lines around the panels: the header, the titles, the rule and the bottom row.
	chrome = 4
	// minPath is the fewest cells for a path that is cut to leave room for what follows it.
	minPath = 12
	// minEditor is the fewest rows for an editor: its box and two lines.
	minEditor = 4
)

// tooSmall returns the text shown instead of the screen in a terminal below the minimum size.
func tooSmall(width, height int) (string, bool) {
	text := fmt.Sprintf("rvw needs %dx%d, this is %dx%d", minWidth, minHeight, width, height)
	return text, width < minWidth || height < minHeight
}

func (m *root) resize() {
	height := m.body()
	m.tree.Resize(height)
	m.diff.Resize(m.theme.Meter, m.diffWidth(), height)
	m.diagrams.nodes.Resize(height)
	if len(m.session.Diagrams) > 0 {
		m.diagrams.drawing.Describe(m.diagrams.nodes.At())
		m.diagrams.drawing.Resize(m.screen.surface(), m.contentWidth(viewDiagrams), height)
	}
	m.resizePackages()
	if m.view == viewInterface {
		m.changes.Resize(m.theme.Meter, m.contentWidth(viewInterface), height)
	}
	if m.search != nil {
		width, lines := m.searchSize()
		m.search.Resize(m.theme.Meter, width, lines)
	}
	if m.finish != nil {
		m.resizeFinish()
	} else if e := m.editor; e != nil {
		e.text.Resize(m.theme.Meter, m.diff.BoxWidth(), max(minEditor, height/2))
		_, y := e.text.Cursor()
		m.diff.SetInset(&diffview.Inset{Replaces: e.id, At: e.at, Rows: e.text.Rows(), Focus: y})
	}
	_, text := m.scrolledText()
	m.keysTop = max(0, min(m.keysTop, len(text)-m.dialogHeight()))
}

// body is the lines of a panel's content.
func (m *root) body() int {
	height := m.height - chrome
	if _, ok := m.notice(); ok {
		height--
	}
	return max(0, height)
}

func (m *root) diffWidth() int { return m.contentWidth(viewFiles) }

func (m *root) onePanel(v view) bool {
	return m.width < twoPanels || v == viewFiles && m.hideTree
}

func (m *root) contentWidth(v view) int {
	if m.onePanel(v) {
		return m.width
	}
	return m.width - listWidth - 1
}

func (m *root) View() tea.View {
	v := tea.NewView(m.frame())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.KeyboardEnhancements.ReportEventTypes = true
	v.Cursor = m.textCursor()
	v.Images = m.images()
	return v
}

// images returns the pictures over the frame. A terminal draws them over the text, so none shows under a dialog, but
// they stay in the view, because the terminal gets a picture again that was gone from it.
func (m *root) images() []tea.Image {
	charts := m.charts()
	_, small := tooSmall(m.width, m.height)
	if charts == nil || small || !m.loaded {
		return nil
	}
	images := charts.drawing.Images(image.Pt(m.width-m.contentWidth(m.view), panelTop))
	if m.over(m.width-1) != panelDiff || m.dialog != dialogNone || m.finish != nil {
		for i := range images {
			images[i].Clip = &image.Rectangle{}
		}
	}
	return images
}

// textCursor returns where the terminal shows its cursor: in the text that has the keys.
func (m *root) textCursor() *tea.Cursor {
	if _, small := tooSmall(m.width, m.height); small {
		return nil
	}
	switch m.mode() {
	case modeEditor, modeFinishSummary:
	case modeFilter:
		room := m.filterRoom(m.listCells())
		return tea.NewCursor(len(filterSign)+m.filtering.Cursor(m.theme.Meter, room), 1)
	case modeSearch:
		left, top := m.boxAt(m.searchSize())
		x, y := m.search.Cursor(m.theme.Meter)
		return tea.NewCursor(left+2+x, top+1+y)
	default:
		return nil
	}
	if m.finish != nil {
		x, y := m.finishCursor()
		if y >= m.height-1 || x >= m.width {
			return nil
		}
		return tea.NewCursor(x, y)
	}
	left, top := m.diff.InsetAt()
	x, y := m.editor.text.Cursor()
	x, y = x+left+m.width-m.diffWidth(), y+top
	if y < 0 || y >= m.body() || x >= m.width {
		return nil
	}
	return tea.NewCursor(x, y+panelTop)
}

func (m *root) frame() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	fit := m.theme.Meter.Fit
	if text, small := tooSmall(m.width, m.height); small {
		return m.theme.Text.Render(fit(text, m.width))
	}
	lines := []string{m.header()}
	if m.loaded {
		lines = append(lines, m.panels())
	} else {
		lines = append(lines, fit(" Loading…", m.width), m.rule(heavy, "", m.width))
		lines = append(lines, blank(m.width, m.body()))
	}
	if n, ok := m.notice(); ok {
		lines = append(lines, m.drawNotice(n))
	}
	lines = append(lines, m.bottom())
	screen := strings.Join(lines, "\n")
	if m.finish != nil {
		screen = m.finishBox(screen)
	}
	switch m.dialog {
	case dialogQuit:
		text := quitText
		if m.unsaved() {
			text += "\n\nThe text you are writing is unsaved. Quitting loses it."
		}
		return m.ask(screen, "Quit", text)
	case dialogDrop:
		return m.ask(screen, "Unsaved text", "Drop the text you wrote?")
	case dialogDelete:
		return m.ask(screen, "Delete", "Delete this comment?\n\n"+m.theme.Meter.Fit(m.deleting.Body, min(askWidth, m.width-4)))
	case dialogDeleteAll:
		return m.ask(screen, "Delete all", "Delete "+plural(len(m.deletingAll), "comment")+"?")
	case dialogDiscard:
		return m.ask(screen, "Discard review", "Discard this review?\n\nIts comments and its summary are deleted, and the agent gets no review.")
	case dialogFiles:
		return m.filesBox(screen)
	case dialogNeighbours:
		return m.neighboursBox(screen)
	case dialogEnded:
		return m.ask(screen, m.endedTitle(), strings.TrimSpace(m.lastWords.text+"\n\n"+m.lastWords.copied))
	case dialogKeys, dialogMoved, dialogReport:
		title, all := m.scrolledText()
		last := min(len(all), m.keysTop+m.dialogHeight())
		if last-m.keysTop < len(all) {
			title += fmt.Sprintf("  %d-%d of %d", m.keysTop+1, last, len(all))
		}
		return m.overlay(screen, title, all[m.keysTop:last])
	case dialogSearch:
		return m.searchBox(screen)
	case dialogSymbols:
		return m.symbolsBox(screen)
	case dialogNamesOnLine:
		return m.namesOnLineBox(screen)
	case dialogCode:
		return m.codeBox(screen)
	case dialogNone:
	}
	return screen
}

// bottom draws the last row: a message, or the keys.
func (m *root) bottom() string {
	if m.flash != "" && !m.mode().alone() {
		return m.theme.Text.Render(m.theme.Meter.Fit(" "+m.flash, m.width))
	}
	return m.theme.Quiet.Render(m.theme.Meter.Fit(" "+hints(m.mode(), m.has(), m.width-1), m.width))
}

func blank(width, height int) string {
	lines := make([]string, max(0, height))
	for i := range lines {
		lines[i] = strings.Repeat(" ", max(0, width))
	}
	return strings.Join(lines, "\n")
}

// ends draws left and right at the two ends of a line. Left is cut when both do not fit.
func (m *root) ends(left, right string, width int, style lipgloss.Style) string {
	room := width - m.theme.Meter.Width(right) - 1
	if right == "" || room < 1 {
		return style.Render(m.theme.Meter.Fit(left, width))
	}
	return style.Render(m.theme.Meter.Fit(left, room)) + m.theme.Quiet.Render(m.theme.Meter.Label(" "+right))
}

func (m *root) header() string {
	if !m.loaded {
		return m.theme.Quiet.Render(m.theme.Meter.Fit(" rvw", m.width))
	}
	view, right := m.drawnTabs(), fmt.Sprintf("%d/%d", len(m.facts.Viewed), len(m.session.Files))
	if m.countsFit() {
		right += fmt.Sprintf(" viewed  %s", plural(len(m.session.Comments), "comment"))
	}
	for _, more := range []string{m.totals(), m.hiding()} {
		with := more + "  " + right
		if more != "" && m.theme.Meter.Width(" rvw  "+m.session.Source+"  "+view+with)+2 <= m.width {
			right = with
		}
	}
	left := view
	if name := " rvw  " + m.session.Source + "  "; m.theme.Meter.Width(name+view+right)+1 <= m.width || m.width >= twoPanels {
		room := m.width - m.theme.Meter.Width(view+right) - 1
		left = trimEnd(m.theme.Meter.Fit(name, min(room, m.theme.Meter.Width(name)))) + "  " + view
	}
	return m.ends(left, right, m.width, m.theme.Text)
}

// totals returns the lines added and removed in all files, and "" until they are counted.
func (m *root) totals() string {
	if !m.countsDone {
		return ""
	}
	var all reviewapi.FileCount
	for _, c := range m.facts.Counts {
		all.Added += c.Added
		all.Deleted += c.Deleted
	}
	return filetree.CountText(all)
}

func (m *root) hiding() string {
	if m.session.HideWhitespace {
		return "whitespace hidden"
	}
	return ""
}

// countsFit reports whether the header is wide enough for how much each view has.
func (m *root) countsFit() bool { return m.width >= 2*minWidth }

// tab is the name of a view in the header, with its key.
type tab struct {
	text string
	view view
}

// tabs returns the views that may have content.
func (m *root) tabs() []tab {
	var out []tab
	add := func(name string, count int, v view) {
		if m.countsFit() {
			name += fmt.Sprintf(" (%d)", count)
		}
		out = append(out, tab{name, v})
	}
	add(showFiles.name+" Files", len(m.session.Files), viewFiles)
	if n := len(m.session.Diagrams); n > 0 {
		add(showDiagrams.name+" Diagrams", n, viewDiagrams)
	}
	if m.has()&hasInterface != 0 {
		if n, ok := m.changes.Count(); ok {
			add(showInterface.name+" Interface", n, viewInterface)
		} else {
			out = append(out, tab{showInterface.name + " Interface", viewInterface})
		}
	}
	if m.packages.graph != nil {
		add(showPackages.name+" Packages", m.packages.graph.Changed(), viewPackages)
	} else if m.session.Packages {
		out = append(out, tab{showPackages.name + " Packages", viewPackages})
	}
	return out
}

// drawnTabs draws the names of the views, the shown one in brackets.
func (m *root) drawnTabs() string {
	var out strings.Builder
	for _, tab := range m.tabs() {
		if tab.view == m.view {
			out.WriteString("[" + tab.text + "]")
		} else {
			out.WriteString(" " + tab.text + " ")
		}
	}
	return trimEnd(out.String())
}

func trimEnd(text string) string { return strings.TrimRight(text, " ") }

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (m *root) panels() string {
	p := m.activePanels()
	if m.onePanel(m.view) {
		if *p.focus == panelDiff {
			return p.right(m, m.width)
		}
		return p.left(m, m.width)
	}
	left := strings.Split(p.left(m, m.listCells()), "\n")
	right := strings.Split(p.right(m, m.contentWidth(m.view)), "\n")
	for i := range left {
		border := m.theme.Quiet.Render(" │")
		if i == 1 {
			border = m.rule(m.weight(panelList), "", 1) + m.theme.Quiet.Render("┼")
		}
		left[i] += border + right[i]
	}
	return strings.Join(left, "\n")
}

// title draws a panel's title row and its rule.
func (m *root) title(p panel, left, right string, width int) string {
	return m.ends(left, right, width, m.titleStyle(p)) + "\n" + m.rule(m.weight(p), "", width)
}

func (m *root) titleStyle(p panel) lipgloss.Style {
	if p == m.focused() {
		return m.theme.Strong
	}
	return m.theme.Text
}

// weight is that of the line below a title, which is heavy where the focus is.
type weight string

const (
	light weight = "─"
	heavy weight = "━"
)

func (m *root) weight(p panel) weight {
	if p == m.focused() {
		return heavy
	}
	return light
}

// rule draws the line below a title, with name written in it.
func (m *root) rule(w weight, name string, width int) string {
	line, style := string(w), m.theme.Quiet
	if w == heavy {
		style = m.theme.Focus
	}
	if name != "" {
		name = line + " " + name + " "
	}
	return style.Render(name + strings.Repeat(line, max(0, width-len([]rune(name)))))
}

// sides draws the rule over a diff that is side by side.
func (m *root) sides() string {
	left := m.diff.LeftWidth()
	before, after := m.weight(panelDiff), m.weight(panelDiff)
	if m.diff.Side() == diffview.Old {
		after = light
	} else {
		before = light
	}
	return m.rule(before, "Old", left) + m.theme.Quiet.Render("┼") + m.rule(after, "New", m.diffWidth()-left-1)
}

func (m *root) cursor(p panel) theme.Cursor {
	if p == m.focused() && m.finish == nil && m.dialog == dialogNone {
		return theme.CursorActive
	}
	return theme.CursorResting
}

// listCells is the width of the left panel.
func (m *root) listCells() int {
	if m.width < twoPanels {
		return m.width
	}
	return listWidth - 1
}

func (m *root) listPanel(width int) string {
	if m.filter != "" && m.filter == m.unmatched {
		return m.filterTitle(width) + "\n" + m.message(fmt.Sprintf("No file matches %q", m.filter), width)
	}
	if m.filter != "" || m.filtering != nil {
		return m.filterTitle(width) + "\n" + m.tree.View(m.theme, m.facts, width, m.cursor(panelList))
	}
	order := "  tree order"
	if len(m.session.Steps) > 0 && m.order == reviewapi.OrderAgent {
		order = "  agent order"
	}
	return m.title(panelList, " Files"+order, fmt.Sprint(len(m.session.Files)), width) + "\n" +
		m.tree.View(m.theme, m.facts, width, m.cursor(panelList))
}

func (m *root) diffPanel(width int) string {
	if group, files, ok := m.group(); ok {
		return m.groupPanel(width, group, files)
	}
	file := m.shown
	if file == none {
		file = m.wanted
	}
	if file == none {
		return m.title(panelDiff, "", "", width) + "\n" + m.message("Nothing to show.", width)
	}
	f := m.session.Files[file]
	sign, about := " "+string(f.Status)+" ", ""
	if f.Status == reviewapi.FileRenamed {
		about = " (was " + f.OldPath + ")"
	}
	if counts := m.countText(file); counts != "" {
		about += "  " + counts
	}
	right := "not viewed"
	if m.facts.Viewed[file] {
		right = theme.Viewed + " viewed"
	}
	left := sign + f.Path() + about
	if room := width - m.theme.Meter.Width(sign+about+right) - 2; room >= minPath {
		left = sign + m.theme.Meter.CutStart(f.Path(), room) + about
	}
	if round := m.roundText(file); round != "" {
		if with := round + "  " + right; m.theme.Meter.Width(left+with)+2 <= width {
			right = with
		}
	}
	title := m.title(panelDiff, left, right, width) + "\n"
	if m.diff.Split() {
		title = m.ends(left, right, width, m.titleStyle(panelDiff)) + "\n" + m.sides() + "\n"
	}
	if m.shown == none {
		return title + m.message(m.placeholder, width)
	}
	cursor, inset := m.cursor(panelDiff), ""
	if m.editor != nil && m.finish == nil {
		cursor, inset = theme.CursorResting, m.editor.text.View(m.theme, theme.CursorActive)
	}
	return title + m.diff.View(m.theme, cursor, inset)
}

func (m *root) message(text string, width int) string {
	return m.theme.Quiet.Render(m.theme.Meter.Fit(" "+text, width)) + "\n" + blank(width, m.body()-1)
}

const quitText = "Quit this view of the review?\n\n" +
	"What you did stays saved. When no other view is open, rvw ends without a result."

func (m *root) keysLines() []string {
	var lines []string
	for _, s := range sections(m.panelMode(), m.has()) {
		if s.title != "" {
			lines = append(lines, "", s.title)
		}
		for _, e := range s.keys {
			lines = append(lines, m.theme.Meter.Fit(e.name, 11)+e.help)
		}
	}
	return lines
}

// scrolledText is the title and the text of the window that keysTop scrolls.
func (m *root) scrolledText() (title string, lines []string) {
	switch m.dialog {
	case dialogReport:
		for _, text := range m.changes.Coverage() {
			lines = append(lines, m.theme.Meter.Wrap(text, min(searchWidth, m.width-4))...)
		}
		return "Interface report", lines
	case dialogKeys:
		return "Keys", m.keysLines()
	case dialogMoved:
		return "Moved comments", m.movedLines()
	default:
		return "", nil
	}
}

// dialogHeight is the most lines of text that a dialog shows.
func (m *root) dialogHeight() int { return max(1, m.height-chrome) }

// askWidth is the widest text of a question.
const askWidth = 48

// ask draws a dialog with a question and the keys that answer it, in lines that fit the screen.
func (m *root) ask(screen, title, text string) string {
	width := min(askWidth, m.width-4)
	lines := strings.Split(ansi.Wordwrap(text, width, ""), "\n")
	return m.overlay(screen, title, append(lines, "", hints(m.mode(), m.has(), width)))
}

// overlay draws a dialog over the screen, in the middle and above the bottom row.
func (m *root) overlay(screen, title string, text []string) string {
	width := m.theme.Meter.Width(title) + 2
	for _, l := range text {
		width = max(width, m.theme.Meter.Width(l))
	}
	width = min(width, m.width-4)
	drawn := make([]string, len(text))
	for i, l := range text {
		drawn[i] = m.theme.Meter.Fit(l, width)
	}
	return m.box(screen, title, drawn, width)
}

// box draws a border with a title around lines that are width cells wide, over the screen.
func (m *root) box(screen, title string, text []string, width int) string {
	title = trimEnd(m.theme.Meter.Fit(title, width-1))
	lines := []string{"╭─ " + title + " " + strings.Repeat("─", max(0, width-m.theme.Meter.Width(title)-1)) + "╮"}
	for _, l := range text {
		lines = append(lines, "│ "+l+" │")
	}
	lines = append(lines, "╰"+strings.Repeat("─", width+2)+"╯")
	x, y := m.boxAt(width, len(text))
	if y == 0 {
		// The ends of the header beside the box would read as other words.
		_, rest, _ := strings.Cut(screen, "\n")
		screen = strings.Repeat(" ", m.width) + "\n" + rest
	}
	return m.theme.Meter.Overlay(screen, strings.Join(lines, "\n"), x, y)
}

// boxAt returns the corner of a dialog with that many cells and lines of text.
func (m *root) boxAt(width, height int) (x, y int) {
	return (m.width - width - 4) / 2, max(0, (m.height-3-height)/2)
}
