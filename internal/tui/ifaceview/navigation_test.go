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
