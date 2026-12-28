package tui

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
)

func pageReply(m *root, q ifaceview.Query, page reviewapi.ReportPage, err error) replied {
	return replyTo(&m.pageRead, func(p reviewapi.ReportPage, err error) tea.Cmd { return m.showPage(q, p, err) }, page, err)
}

func startedWithReport(t *testing.T, page reviewapi.ReportPage, err error) *root {
	t.Helper()
	m := started(t, 110, 24, "a.go")
	msg := review(2, "a.go")
	msg.session.Derives = true
	m.Update(msg)
	press(m, '3')
	m.Update(pageReply(m, m.changes.Query(), page, err))
	return m
}

func TestReportReplySurvivesStatusPolls(t *testing.T) {
	t.Parallel()
	for _, failure := range []error{nil, errors.New("busy")} {
		m := startedWithReport(t, reviewapi.ReportPage{State: reviewapi.DerivationRunning}, failure)
		q := m.changes.Query()
		poll := statusLoaded{status: reviewapi.Status{Generation: 2, Derivation: reviewapi.DerivationComplete}}
		m.Update(poll)
		ready := pageReply(m, q, reviewapi.ReportPage{State: reviewapi.DerivationComplete, Compared: 1, Total: 1, All: 1, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowDerived, Name: "Published"}}}, nil)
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
	page := reviewapi.ReportPage{State: reviewapi.DerivationComplete, Compared: 1, Symbols: 1, All: 2, Total: 2, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowAgent}, {Kind: reviewapi.RowAgent, Index: 1}}, Scope: "arm64", Unchecked: 1, Excluded: 1}
	m.Update(pageReply(m, q, page, nil))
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

func TestReopeningExcludedDirectoriesKeepsPage(t *testing.T) {
	t.Parallel()
	m := startedWithReport(t, reviewapi.ReportPage{State: reviewapi.DerivationExcluded, Excluded: 1}, nil)
	press(m, 'i', 'x')
	q := m.changes.Query()
	m.Update(pageReply(m, q, reviewapi.ReportPage{State: reviewapi.DerivationExcluded, Excluded: 1, Total: 1, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowExcluded, Reason: "outside the build"}}}, nil))
	press(m, 'i', 'x')
	has(t, m, "same report filter", "outside the build")
}

func TestDetailsSayThatPackagesWereNotChecked(t *testing.T) {
	t.Parallel()
	m := startedWithReport(t, reviewapi.ReportPage{State: reviewapi.DerivationUnavailable, Unchecked: 2}, nil)
	has(t, m, "nothing compared", "2 packages not checked")
	m = startedWithReport(t, reviewapi.ReportPage{State: reviewapi.DerivationPartial, Compared: 1, Unchecked: 1, Total: 1, All: 1, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowDerived, Name: "Open"}}}, nil)
	has(t, m, "beside a change", "1 package not checked")
}

func TestReportWindowSaysWhyTheReportCouldNotBeRead(t *testing.T) {
	t.Parallel()
	m := startedWithReport(t, reviewapi.ReportPage{}, errors.New("busy"))
	press(m, 'i')
	has(t, m, "failed read", "Could not read the report. busy")
	lacks(t, m, "failed read", "Waiting for the report")
}

func TestReportWindowKeepsTheListWhenThereIsNothingElseToShow(t *testing.T) {
	t.Parallel()
	m := startedWithReport(t, reviewapi.ReportPage{State: reviewapi.DerivationComplete, Compared: 1, Total: 1, All: 1, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowDerived, Name: "Open"}}}, nil)
	shown := m.changes.Query()
	press(m, 'i', 'u', 'x')
	if got := m.changes.Query(); got != shown {
		t.Errorf("the list changed to %+v, want %+v", got, shown)
	}
}

func TestEmptyListSaysWhyNothingWasCompared(t *testing.T) {
	t.Parallel()
	for state, want := range map[reviewapi.DerivationState]string{
		reviewapi.DerivationExcluded:    "All candidates excluded.",
		reviewapi.DerivationNone:        "No changed Go libraries to compare.",
		reviewapi.DerivationUnavailable: "No packages compared.",
	} {
		has(t, startedWithReport(t, reviewapi.ReportPage{State: state}, nil), string(state), want)
	}
}

func TestReportWindowSaysThatALaterReadFailed(t *testing.T) {
	t.Parallel()
	for _, state := range []reviewapi.DerivationState{reviewapi.DerivationRunning, reviewapi.DerivationComplete} {
		m := startedWithReport(t, reviewapi.ReportPage{State: state}, nil)
		m.Update(pageReply(m, m.changes.Query(), reviewapi.ReportPage{}, errors.New("busy")))
		press(m, 'i')
		has(t, m, string(state), "Could not read the report. busy")
		lacks(t, m, string(state), "Checking changed Go libraries")
	}
}

func TestStatusPollsStayQuickWhileAReplyIsOnItsWay(t *testing.T) {
	t.Parallel()
	for name, waiting := range map[string]func(m *root) *read{
		"nothing":  func(*root) *read { return new(read) },
		"report":   func(m *root) *read { return &m.pageRead },
		"packages": func(m *root) *read { return &m.packagesRead },
	} {
		synctest.Test(t, func(t *testing.T) {
			m := startedWithReport(t, reviewapi.ReportPage{State: reviewapi.DerivationComplete}, nil)
			want := time.Duration(m.session.StatusIntervalMs) * time.Millisecond
			waiting(m).waiting = true
			if name != "nothing" {
				want = derivingInterval
			}
			began := time.Now()
			ended := reviewapi.Status{Generation: 2, CountsDone: true, GeneratedDone: true, Derivation: reviewapi.DerivationComplete}
			if _, ok := m.applyStatus(statusLoaded{status: ended})().(statusDue); !ok {
				t.Fatal("the status is not the only thing asked for")
			}
			if got := time.Since(began); got != want {
				t.Errorf("with %s on its way, the next status comes after %v, want %v", name, got, want)
			}
		})
	}
}
