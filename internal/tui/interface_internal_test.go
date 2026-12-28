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
