package interfaces

import (
	"go/token"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/exp/apidiff"

	"github.com/jacoelho/rvw/internal/iface"
)

func TestUnmappedDiagnostic(t *testing.T) {
	const message = "other.example/p.T: removed"
	rows, status := group("example.com/p", apidiff.Report{Changes: []apidiff.Change{{Message: message}}}, declarations{}, declarations{})
	if status != grouped || len(rows) != 1 {
		t.Fatalf("want one diagnostic, got %+v, %v", rows, status)
	}
	d := rows[0]
	if d.Name != "" || d.Verdict != iface.VerdictBreaking || d.Status != "" || d.Old != nil || d.New != nil || len(d.Messages) != 1 || d.Messages[0] != message {
		t.Errorf("want unlocated breaking diagnostic preserving text, got %+v", d)
	}
}

func TestOutsideSiteIsDiagnostic(t *testing.T) {
	const name = "N"
	const msg = "N: value changed from 1 to 2"
	old := declarations{named: map[string]declaration{name: {obj: types.NewVar(token.NoPos, nil, name, types.Typ[types.Int])}}, subjects: map[string]string{name: name}}
	nw := declarations{named: map[string]declaration{name: {obj: types.NewVar(token.NoPos, nil, name, types.Typ[types.Int]), site: &iface.Site{Path: "p.go"}}}, subjects: old.subjects}
	rows, status := group("example.com/p", apidiff.Report{Changes: []apidiff.Change{{Message: msg}}}, old, nw)
	if status != grouped || len(rows) != 1 || rows[0].Name != "" || rows[0].Status != "" || rows[0].Old != nil || rows[0].New != nil || rows[0].Messages[0] != msg {
		t.Fatalf("want diagnostic, got %+v, %v", rows, status)
	}
}

func TestGroupLimits(t *testing.T) {
	for _, tc := range []struct {
		want        groupStatus
		size, count int
	}{
		{pageOverflow, 257 << 10, 1},
		{reportOverflow, 128 << 10, 129},
	} {
		message := strings.Repeat("x", tc.size)
		changes := make([]apidiff.Change, tc.count)
		for i := range changes {
			changes[i].Message = message
		}
		rows, status := group("example.com/p", apidiff.Report{Changes: changes}, declarations{}, declarations{})
		if status != tc.want || len(rows) != 0 {
			t.Errorf("want status %v and no partial package, got %v and %d rows", tc.want, status, len(rows))
		}
	}
}
