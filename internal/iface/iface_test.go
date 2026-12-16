package iface_test

import (
	"fmt"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

func at(file int, a, b int) *iface.Range {
	return &iface.Range{Path: "f.go", Lines: source.LineRange{Start: a, End: b}, Marks: &iface.Marks{File: file}}
}

func TestAssociations(t *testing.T) {
	agent := []iface.Entry{
		{Name: "other", New: at(1, 10, 12)},
		{Name: "F and G", Old: at(7, 20, 20), New: at(7, 12, 14), Impact: iface.ImpactCompatible},
		{Name: "wrong side", New: at(7, 20, 20)},
		{Name: "before", New: at(7, 1, 9)},
		{Name: "cause", New: at(7, 30, 30)},
	}
	r := derive(t, agent, func(req iface.Request) (iface.Outcome, error) {
		req.Emit("m", []iface.Extracted{
			{Name: "G", Old: site("f.go", 20, 20), Verdict: iface.VerdictBreaking},
			{Name: "F", New: site("f.go", 10, 12), Verdict: iface.VerdictCompatible},
			{Name: "H", New: site("outside", 1, 3), NewCause: site("f.go", 30, 30)},
		})
		return iface.Outcome{}, nil
	})
	if r.All != 7 || r.AgentCount() != 5 || r.Symbols[0].Name != "F" || r.Symbols[2].New.Marks != nil || r.Symbols[2].NewCause.Marks == nil {
		t.Fatalf("report %+v", r)
	}
	for i := range 2 {
		p := mustPage(t, r, iface.Selection{Filter: "matches", Row: &i, Limit: 1})
		if p.Total != 1 || p.Rows[0].Index != 1 || p.Rows[0].Matches != 2 || p.Rows[0].Different != (i == 1) {
			t.Fatalf("overlap %+v", p)
		}
	}
	if p := mustPage(t, r, iface.Selection{Filter: "breaking", Limit: 2}); p.Total != 1 || p.Rows[0].Index != 1 {
		t.Fatalf("filtered %+v", p)
	}
}

func TestOverlappingEntries(t *testing.T) {
	agent := make([]iface.Entry, 500)
	for i := range agent {
		agent[i] = iface.Entry{Name: fmt.Sprint(i), New: at(7, 1, 1), Impact: []iface.Impact{iface.ImpactNone, iface.ImpactAdditive, iface.ImpactBreaking}[i%3]}
	}
	rows := make([]iface.Extracted, 5000)
	for i := range rows {
		rows[i] = iface.Extracted{Package: "p", Name: fmt.Sprintf("F%04d", i), New: site("f.go", 1, 1), Verdict: iface.VerdictBreaking}
	}
	r := derive(t, agent, func(req iface.Request) (iface.Outcome, error) {
		req.Emit("p", rows)
		return iface.Outcome{}, nil
	})
	if r.All != 5000 || r.AgentCount() != 500 {
		t.Fatalf("counts %d %d", r.All, r.AgentCount())
	}
	p := mustPage(t, r, iface.Selection{Filter: "matches", Row: new(4999), Offset: 495, Limit: 10})
	if p.Total != 500 || len(p.Rows) != 5 || p.Rows[4].Matches != 5000 || p.Rows[4].Index != 499 || p.Rows[0].Different || !p.Rows[1].Different || p.Rows[2].Different {
		t.Fatalf("last matches %+v", p)
	}
}

func mustPage(t *testing.T, r *iface.Report, q iface.Selection) iface.Page {
	t.Helper()
	p, err := r.Page(q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInvalidSelection(t *testing.T) {
	r := iface.Pending(nil, nil)
	for _, q := range []iface.Selection{
		{Filter: "diagnostic", Limit: 1},
		{Filter: iface.FilterMatches, Limit: 1},
		{Filter: iface.FilterMatches, Row: new(0), Limit: 1},
		{Filter: iface.FilterAgent, Package: "m/p", Limit: 1},
		{Filter: iface.FilterAll, Row: new(0), Limit: 1},
		{Filter: iface.FilterBreaking, Offset: 1, Limit: 1},
		{Filter: iface.FilterAll, Limit: 101},
	} {
		if _, err := r.Page(q); err == nil {
			t.Errorf("accepted invalid selection %+v", q)
		}
	}
}
