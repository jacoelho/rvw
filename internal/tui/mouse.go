package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/diffview"
)

// wheelRows is the rows that one step of the wheel scrolls.
const wheelRows = 3

func (m *root) mouse(msg tea.MouseMsg) tea.Cmd {
	at := msg.Mouse()
	if _, small := tooSmall(m.width, m.height); small || !m.loaded {
		return nil
	}
	switch msg.(type) {
	case tea.MouseWheelMsg:
		m.wheel(at)
	case tea.MouseReleaseMsg:
		m.dragging = false
	case tea.MouseMotionMsg:
		if m.dragging {
			m.diff.Drag(at.Y - panelTop)
		}
	case tea.MouseClickMsg:
		m.dragging = false
		if at.Button == tea.MouseLeft {
			m.flash = ""
			return m.click(at)
		}
	}
	return nil
}

// panelTop is the first line of the panels' content, below the header, the titles and their rule.
const panelTop = chrome - 1

// over returns the panel at a column.
func (m *root) over(x int) panel {
	if m.width < twoPanels {
		return m.focused()
	}
	if x < listWidth {
		return panelList
	}
	return panelDiff
}

func (m *root) wheel(at tea.Mouse) {
	down, right := 0, 0
	switch at.Button {
	case tea.MouseWheelUp:
		down = -1
	case tea.MouseWheelDown:
		down = 1
	case tea.MouseWheelLeft:
		right = -1
	case tea.MouseWheelRight:
		right = 1
	default:
		return
	}
	list, charts := m.over(at.X) == panelList, m.charts()
	switch {
	case m.dialog == dialogKeys, m.dialog == dialogMoved:
		m.keysTop += down * wheelRows
	case m.dialog == dialogCode:
		m.scrollCode(down * wheelRows)
		m.codeSideways(right * sidewaysStep)
	case m.dialog != dialogNone:
		m.move(down)
	case m.finish != nil:
		m.finish.view.Move(down)
	case m.view == viewPackages && m.packages.graph == nil:
	case charts != nil && list:
		charts.nodes.Scroll(down * wheelRows)
	case charts != nil:
		charts.drawing.Move(down * wheelRows)
		charts.drawing.Sideways(right * sidewaysStep)
	case m.view == viewInterface && list:
		m.changes.Scroll(down * wheelRows)
	case m.view == viewInterface:
		m.changes.Details().Scroll(down * wheelRows)
	case list:
		m.tree.Scroll(down * wheelRows)
	default:
		m.diff.Scroll(down * wheelRows)
		if right != 0 {
			m.diff.Sideways(right * sidewaysStep)
		}
	}
}

// click acts on what is at a cell. While a question, a window other than the search or an editor is open, clicks
// do nothing, so that none loses a text.
func (m *root) click(at tea.Mouse) tea.Cmd {
	switch {
	case m.dialog == dialogSearch:
		return m.clickSearch(at)
	case m.dialog != dialogNone || m.editor != nil:
		return nil
	case m.finish != nil:
		return m.clickFinish(at)
	}
	m.filtering = nil
	if at.Y == 0 {
		m.clickHeader(at.X)
		return nil
	}
	line, p := at.Y-panelTop, m.over(at.X)
	if line < 0 || line >= m.body() {
		return nil
	}
	if m.view == viewInterface {
		m.changesFocus = p
		if p == panelList {
			m.changes.Click(line)
		} else {
			m.changes.Details().Click(line)
		}
		return nil
	}
	if m.view == viewPackages && m.packages.graph == nil {
		return nil
	}
	if charts := m.charts(); charts != nil {
		charts.focus = p
		if p == panelList && charts.nodes.Click(line) && len(charts.nodes.Node().Files) > 0 {
			return m.openFiles(charts.nodes.Node())
		}
		return nil
	}
	if _, _, ok := m.group(); ok && p == panelDiff {
		return nil
	}
	if p == panelDiff {
		m.focus = panelDiff
		if m.shown != none {
			m.dragging = m.diff.Click(at.X-m.width+m.diffWidth(), line)
		}
		return nil
	}
	return m.clickList(line)
}

// clickSearch opens the result at a cell of the search window.
func (m *root) clickSearch(at tea.Mouse) tea.Cmd {
	width, height := m.searchSize()
	left, top := m.boxAt(width, height)
	if x := at.X - left - 2; x >= 0 && x < width && m.search.Click(at.Y-top-1) {
		return m.chooseFound()
	}
	return nil
}

func (m *root) clickList(line int) tea.Cmd {
	m.focus = panelList
	if !m.tree.Click(line) {
		return nil
	}
	if _, ok := m.tree.File(); !ok {
		m.tree.Fold()
		return nil
	}
	if m.width < twoPanels {
		m.focus = panelDiff
		m.diff.SetSide(diffview.New)
	}
	return m.follow()
}

// clickHeader shows the view whose name is at a column.
func (m *root) clickHeader(x int) {
	drawn := ansi.Strip(m.header())
	for _, tab := range slices.Backward(m.tabs()) {
		at := strings.LastIndex(drawn, tab.text)
		if at < 0 {
			continue
		}
		from := m.theme.Meter.Width(drawn[:at])
		if from <= x && x < from+len(tab.text) {
			m.view = tab.view
			return
		}
		drawn = drawn[:at]
	}
}

func (m *root) clickFinish(at tea.Mouse) tea.Cmd {
	if m.finish.busy {
		return nil
	}
	width, height := m.finishSize()
	left, top := m.boxAt(width, height)
	x, y := at.X-left-2, at.Y-top-1
	if x < 0 || x >= width || y < 0 || y >= height {
		return nil
	}
	m.finish.note = ""
	if m.finish.view.Click(x, y, strings.Count(m.drawnSummary(), "\n")+1) {
		return m.pressButton()
	}
	return nil
}
