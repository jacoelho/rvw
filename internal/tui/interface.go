package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
)

func (m *root) actInInterface(a action) tea.Cmd {
	switch a {
	case actReport:
		m.dialog, m.keysTop = dialogReport, 0
	case actUnchecked, actExcluded:
		m.dialog, m.changesFocus = dialogNone, panelList
		if a == actExcluded {
			m.changes.ShowExcluded()
		} else {
			m.changes.ShowUnchecked()
		}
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

func (m *root) showPage(q ifaceview.Query, page reviewapi.ReportPage, err error) tea.Cmd {
	if err != nil {
		m.changes.Fail(err.Error())
		return m.readFailed(err)
	}
	m.changes.Show(q, page)
	return nil
}

func (m *root) showQuote(of ifaceview.QuoteOf, quote reviewapi.InterfaceQuote, err error) tea.Cmd {
	failed := ""
	if err != nil {
		failed = err.Error()
	}
	m.changes.ShowQuote(of, quote, failed)
	return m.readFailed(err)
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
