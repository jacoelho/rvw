package ifaceview_test

import (
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
)

func TestAgentBreakingAcrossPages(t *testing.T) {
	var m ifaceview.Model
	seed := make([]reviewapi.InterfaceChange, 41)
	seed[0].Impact, seed[40].Impact = reviewapi.ImpactBreaking, reviewapi.ImpactBreaking
	m.Reset(seed)
	first := reviewapi.ReportPage{State: reviewapi.DerivationNone, Total: 41, All: 41, Rows: make([]reviewapi.ReportRow, 40)}
	for i := range first.Rows {
		first.Rows[i] = reviewapi.ReportRow{Kind: reviewapi.RowAgent, Index: i}
	}
	m.Show(m.Query(), first)
	if !m.NextBreaking(1) || m.Query().Offset != 40 {
		t.Fatal("did not find the breaking change on the next page")
	}
	m.Show(m.Query(), reviewapi.ReportPage{State: reviewapi.DerivationNone, Total: 41, All: 41, Offset: 40, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowAgent, Index: 40}}})
	if !m.NextBreaking(-1) || m.Query().Offset != 0 {
		t.Fatal("did not find the breaking change on the previous page")
	}
}

func TestPublishAcrossAgentPages(t *testing.T) {
	seed := make([]reviewapi.InterfaceChange, 41)
	seed[40].Name, seed[40].Impact = "Last", reviewapi.ImpactBreaking
	for _, provisional := range []bool{false, true} {
		var m ifaceview.Model
		m.Reset(seed)
		page := reviewapi.ReportPage{State: reviewapi.DerivationRunning, Total: 41, All: 41, Rows: make([]reviewapi.ReportRow, 40)}
		m.Show(m.Query(), page)
		m.NextBreaking(1)
		q := m.Query()
		if q.Filter != reviewapi.FilterAgent || q.Offset != 40 {
			t.Fatalf("unstable request during publication: %+v", q)
		}
		page.Offset, page.Rows = 40, []reviewapi.ReportRow{{Kind: reviewapi.RowAgent, Index: 40}}
		if provisional {
			m.Show(q, page)
		}
		page.State, page.All, page.Compared = reviewapi.DerivationComplete, 1, 1
		m.Show(q, page)
		wants(t, m.Heading(), "Last")
	}
}

func TestUnassessedAgentNote(t *testing.T) {
	var m ifaceview.Model
	m.Reset([]reviewapi.InterfaceChange{{Name: "Entry", Note: "Callers may need changes"}})
	m.Show(m.Query(), reviewapi.ReportPage{State: reviewapi.DerivationNone, Total: 1, All: 1, Rows: []reviewapi.ReportRow{{Kind: reviewapi.RowAgent}}})
	wants(t, m.Title(), "Agent's changes, 0 breaking")
	wants(t, both(&m), "Agent · Callers may need changes")
}
