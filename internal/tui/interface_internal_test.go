package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/jacoelho/rvw/internal/reviewapi"
)

func TestReportReplySurvivesStatusPolls(t *testing.T) {
	t.Parallel()
	for _, failure := range []error{nil, errors.New("busy")} {
		m := started(t, 110, 24, "a.go")
		msg := review(2, "a.go")
		msg.session.Derives = true
		m.Update(msg)
		m.view = viewInterface
		q := m.changes.Query()
		reply := func(p reviewapi.ReportPage, err error) replied {
			return replyTo(&m.pageRead, func(page reviewapi.ReportPage, err error) tea.Cmd { return m.showPage(q, page, err) }, p, err)
		}
		m.Update(reply(reviewapi.ReportPage{State: reviewapi.DerivationRunning}, failure))
		poll := statusLoaded{status: reviewapi.Status{Generation: 2, Derivation: reviewapi.DerivationComplete}}
		m.Update(poll)
		ready := reply(reviewapi.ReportPage{State: reviewapi.DerivationComplete, Compared: 1, Total: 1, All: 1, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowDerived, Name: "Published"}}}, nil)
		m.Update(poll)
		m.Update(poll)
		m.Update(ready)
		has(t, m, "after publication", "Published")
	}
}

func TestInterfaceReportIsSeparate(t *testing.T) {
	t.Parallel()
	m := started(t, 110, 24, "a.go")
	msg := review(2, "a.go")
	msg.session.Interface = []reviewapi.InterfaceChange{{Name: "Open"}, {Name: "Close", Impact: reviewapi.ImpactBreaking}}
	m.Update(msg)
	press(m, '3')
	q := m.changes.Query()
	page := reviewapi.ReportPage{State: reviewapi.DerivationComplete, Compared: 1, Symbols: 1, All: 2, Total: 2, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowAgent}, {Kind: reviewapi.RowAgent, Index: 1}}, Scope: "arm64", Excluded: 1}
	m.Update(replyTo(&m.pageRead, func(p reviewapi.ReportPage, err error) tea.Cmd { return m.showPage(q, p, err) }, page, nil))
	lacks(t, m, "row", "arm64")
	press(m, 'i')
	has(t, m, "report", "1 directory excluded", "arm64", "1 breaking", "1 unspecified")
	press(m, tea.KeyEsc)
	lacks(t, m, "back", "arm64")
	has(t, m, "back", "Open")
	for key, filter := range map[rune]reviewapi.ReportFilter{'u': reviewapi.FilterUnchecked, 'x': reviewapi.FilterExcluded} {
		press(m, 'i', key)
		if got := m.changes.Query().Filter; got != filter {
			t.Errorf("report key %c opened %q, want %q", key, got, filter)
		}
	}
}
