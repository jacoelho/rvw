package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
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
)

// tooSmall returns the text shown instead of the screen in a terminal below the minimum size.
func tooSmall(width, height int) (string, bool) {
	text := fmt.Sprintf("rvw needs %dx%d, this is %dx%d", minWidth, minHeight, width, height)
	return text, width < minWidth || height < minHeight
}

func (m *root) resize() {
	height := max(0, m.height-chrome)
	m.tree.Resize(height)
	m.diff.Resize(height)
	m.keysTop = max(0, min(m.keysTop, len(m.keysLines())-m.dialogHeight()))
}

func (m *root) View() tea.View {
	v := tea.NewView(m.frame())
	v.AltScreen = true
	return v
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
		lines = append(lines, fit(" Loading…", m.width), strings.Repeat("━", m.width))
		lines = append(lines, blank(m.width, m.height-chrome))
	}
	lines = append(lines, m.theme.Quiet.Render(fit(" "+hints(m.mode(), m.width-1), m.width)))
	screen := strings.Join(lines, "\n")
	switch m.dialog {
	case dialogQuit:
		return m.overlay(screen, "Quit", quitText)
	case dialogKeys:
		all := m.keysLines()
		return m.overlay(screen, "Keys", all[m.keysTop:min(len(all), m.keysTop+m.dialogHeight())])
	case dialogNone:
	}
	return screen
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
	files := len(m.session.Files)
	view, right := "[1 Files]", fmt.Sprintf("%d/%d", m.viewed, files)
	if m.width >= 2*minWidth {
		view = fmt.Sprintf("[1 Files %d]", files)
		right += fmt.Sprintf(" viewed  %s", plural(len(m.session.Comments), "comment"))
	}
	left := view
	if name := " rvw  " + m.session.Source + "  "; m.theme.Meter.Width(name+view+right)+1 <= m.width || m.width >= twoPanels {
		room := m.width - m.theme.Meter.Width(view+right) - 1
		left = strings.TrimRight(m.theme.Meter.Fit(name, min(room, m.theme.Meter.Width(name))), " ") + "  " + view
	}
	return m.ends(left, right, m.width, m.theme.Text)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (m *root) panels() string {
	if m.width < twoPanels {
		if m.focus == panelDiff {
			return m.diffPanel(m.width)
		}
		return m.listPanel(m.width)
	}
	left := strings.Split(m.listPanel(listWidth-1), "\n")
	right := strings.Split(m.diffPanel(m.width-listWidth-1), "\n")
	for i := range left {
		border := " │"
		if i == 1 {
			border = "─┼"
			if m.focus == panelList {
				border = "━┼"
			}
		}
		left[i] += m.theme.Quiet.Render(border) + right[i]
	}
	return strings.Join(left, "\n")
}

// title draws a panel's title row and its rule, which is heavy in the panel with the focus.
func (m *root) title(p panel, left, right string, width int) string {
	style, rule, ruleStyle := m.theme.Text, "─", m.theme.Quiet
	if p == m.focus {
		style, rule, ruleStyle = m.theme.Strong, "━", m.theme.Text
	}
	return m.ends(left, right, width, style) + "\n" + ruleStyle.Render(strings.Repeat(rule, width))
}

func (m *root) cursor(p panel) theme.Cursor {
	if p == m.focus {
		return theme.CursorActive
	}
	return theme.CursorResting
}

func (m *root) listPanel(width int) string {
	order := "  tree order"
	if len(m.session.Steps) > 0 {
		order = "  agent order"
	}
	return m.title(panelList, " Files"+order, fmt.Sprint(len(m.session.Files)), width) + "\n" +
		m.tree.View(m.theme, m.facts, width, m.cursor(panelList))
}

func (m *root) diffPanel(width int) string {
	file := m.shown
	if file == none {
		file = m.wanted
	}
	if file == none {
		return m.title(panelDiff, "", "", width) + "\n" + m.message("Nothing to show.", width)
	}
	f := m.session.Files[file]
	left := " " + string(f.Status) + " " + shownPath(f)
	if f.Status == reviewapi.FileRenamed {
		left += " (was " + f.OldPath + ")"
	}
	if c, ok := m.facts.Counts[file]; ok {
		left += "  " + filetree.CountText(c)
	}
	right := "not viewed"
	if m.facts.Viewed[file] {
		right = theme.Viewed + " viewed"
	}
	title := m.title(panelDiff, left, right, width) + "\n"
	if m.shown == none {
		return title + m.message(m.notice, width)
	}
	return title + m.diff.View(m.theme, width, m.cursor(panelDiff))
}

func (m *root) message(text string, width int) string {
	return m.theme.Quiet.Render(m.theme.Meter.Fit(" "+text, width)) + "\n" + blank(width, m.height-chrome-1)
}

var quitText = []string{
	"Quit this view of the review?",
	"",
	"What you did stays saved. When no other",
	"view is open, rvw ends without a result.",
}

func (m *root) keysLines() []string {
	under := modeList
	if m.focus == panelDiff {
		under = modeDiff
	}
	var lines []string
	for _, e := range available(under) {
		lines = append(lines, m.theme.Meter.Fit(e.name, 11)+e.help)
	}
	return lines
}

// dialogHeight is the most lines of text that a dialog shows.
func (m *root) dialogHeight() int { return max(1, m.height-chrome) }

// overlay draws a dialog over the screen, in the middle and above the bottom row.
func (m *root) overlay(screen, title string, text []string) string {
	width := m.theme.Meter.Width(title) + 2
	for _, l := range text {
		width = max(width, m.theme.Meter.Width(l))
	}
	width = min(width, m.width-4)
	lines := []string{"╭─ " + title + " " + strings.Repeat("─", max(0, width-m.theme.Meter.Width(title)-1)) + "╮"}
	for _, l := range text {
		lines = append(lines, "│ "+m.theme.Meter.Fit(l, width)+" │")
	}
	lines = append(lines, "╰"+strings.Repeat("─", width+2)+"╯")
	x := (m.width - width - 4) / 2
	y := max(0, (m.height-1-len(lines))/2)
	return m.theme.Meter.Overlay(screen, strings.Join(lines, "\n"), x, y)
}
