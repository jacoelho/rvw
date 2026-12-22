package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
)

func (m *root) actInInterface(a action) tea.Cmd {
	switch a {
	case actShowInterface:
		m.view = viewInterface
	case actNextChanges:
		m.changes.NextFilter()
	case actNextBreaking, actPreviousBreaking:
		step := 1
		if a == actPreviousBreaking {
			step = -1
		}
		if !m.changes.NextBreaking(step) {
			m.flash = "No more breaking changes."
		}
	case actOpenChange:
		if to, ok := m.changes.OpenRow(); ok {
			return m.openChange(to)
		}
		m.changesFocus = panelDiff
	case actOpenPart:
		if to, ok := m.changes.Open(); ok {
			return m.openChange(to)
		}
	default:
	}
	return nil
}

func (m *root) openChange(to ifaceview.Target) tea.Cmd {
	at := diffview.Lines{Start: to.Line, End: to.Line}
	if to.Old {
		at.Side = diffview.Old
	}
	return m.openAt(to.File, at)
}

func (m *root) pageLoaded(msg pageLoaded) tea.Cmd {
	if !m.pageRead.ends(msg.request) {
		return nil
	}
	if msg.err != nil {
		m.pageFailed = true
		m.changes.Fail(msg.err.Error())
		return m.readFailed(msg.err)
	}
	m.pageFailed, m.derivation = false, msg.page.State
	m.changes.Show(msg.query, msg.page)
	return nil
}

func (m *root) quoteLoaded(msg quoteLoaded) tea.Cmd {
	if !m.quoteRead.ends(msg.request) {
		return nil
	}
	failed := ""
	if msg.err != nil {
		failed = msg.err.Error()
	}
	m.changes.ShowQuote(msg.of, msg.quote, failed)
	return m.readFailed(msg.err)
}

func (m *root) changesPanel(width int) string {
	total := ""
	if n, ok := m.changes.Total(); ok {
		total = fmt.Sprint(n)
	}
	return m.title(panelList, " "+m.changes.Title(), total, width) + "\n" + m.changes.List(m.theme, width, m.cursor(panelList))
}

func (m *root) detailsPanel(width int) string {
	position := ""
	if at, ok := m.changes.Position(); ok {
		total, _ := m.changes.Total()
		position = fmt.Sprintf("%d of %d", at, total)
	}
	return m.title(panelDiff, " "+m.changes.Heading(), position, width) + "\n" + m.changes.View(m.theme, m.cursor(panelDiff))
}
