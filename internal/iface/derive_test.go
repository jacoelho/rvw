package iface_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

type comparison func(iface.Request) (iface.Outcome, error)

func (comparison) Candidates([]iface.File) []string { return []string{"."} }
func (c comparison) Extract(_ context.Context, req iface.Request) (iface.Outcome, error) {
	return c(req)
}

type placer struct{}

func (placer) Marks(_ context.Context, _ source.Side, path string, lines source.LineRange) (*iface.Marks, error) {
	switch path {
	case "unknown":
		return nil, errors.New("read facts: boom")
	case "outside":
		return nil, nil //nolint:nilnil // unchanged declaration
	default:
		marks := &iface.Marks{File: 7, Runs: make([]source.LineRange, lines.End-lines.Start+1)}
		if lines.Start == 10 {
			marks.Runs[0] = source.LineRange{Start: 10, End: 10}
		}
		return marks, nil
	}
}

func site(path string, start, end int) *iface.Site {
	return &iface.Site{Path: path, Lines: source.LineRange{Start: start, End: end}}
}

func derive(t *testing.T, agent []iface.Entry, run comparison) *iface.Report {
	t.Helper()
	return iface.Derive(t.Context(), run, iface.Request{Dirs: []string{"."}}, placer{}, agent)
}

func TestFailedComparisonDiscardsStagedResults(t *testing.T) {
	for _, tc := range []struct {
		path string
		err  error
		want string
	}{
		{"unknown", nil, "read facts: boom"}, {"f.go", errors.New("worker failed"), "worker failed"},
	} {
		r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
			req.Emit("a", []iface.Extracted{{Package: "a", Name: "A", New: site("f.go", 1, 1)}})
			req.Emit("b", []iface.Extracted{{Package: "b", Name: "B", New: site(tc.path, 1, 1)}})
			return iface.Outcome{}, tc.err
		})
		if r.State != "failed" || !strings.Contains(r.Error, tc.want) || r.All != 0 || r.Compared != 0 {
			t.Fatalf("failure %+v", r)
		}
	}
}

func TestReportLimits(t *testing.T) {
	r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
		req.Emit("a", []iface.Extracted{{Package: "a", Name: "Big", Messages: []string{strings.Repeat("\x01", 50000)}}})
		req.Emit("b", []iface.Extracted{{Package: "b", Name: "Small"}})
		if req.Emit("c", make([]iface.Extracted, iface.MaxDerived)) {
			t.Fatal("continued beyond the remaining budget")
		}
		return iface.Outcome{}, nil
	})
	if r.State != "partial" || r.Compared != 1 || r.All != 1 || r.Symbols[0].Name != "Small" || len(r.Unchecked) != 2 || r.Unchecked[0].Subject != "a" || r.Unchecked[1].Subject != "c" {
		t.Fatalf("budget %+v", r)
	}
}

func TestOmittedScopeDetailsShareOneSummaryRow(t *testing.T) {
	r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
		req.Emit("a", []iface.Extracted{{Package: "a", Name: "A"}})
		return iface.Outcome{OmittedUnchecked: 3, Unchecked: []iface.NotDerived{
			{Scope: iface.ScopeDirectory, Subject: "kept", Reason: "toolchain failed"},
			{Scope: iface.ScopeDirectory, Subject: "huge", Reason: strings.Repeat("x", int(iface.MaxRowBytes))},
		}}, nil
	})
	var summaries []string
	for _, n := range r.Unchecked {
		if n.Scope == iface.ScopeSummary {
			summaries = append(summaries, n.Reason)
		}
	}
	if len(summaries) != 1 || !strings.HasPrefix(summaries[0], "4 unchecked details omitted") {
		t.Fatalf("want one summary counting 4 omitted unchecked details, got %q in %+v", summaries, r.Unchecked)
	}
}

func TestOmittedExclusionsKeepCompleteState(t *testing.T) {
	r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
		req.Emit("a", []iface.Extracted{{Package: "a", Name: "A"}})
		return iface.Outcome{Excluded: []string{strings.Repeat("x", int(iface.MaxRowBytes)+1)}}, nil
	})
	if r.State != iface.StateComplete || len(r.Unchecked) != 0 || len(r.Excluded) != 1 || !strings.HasPrefix(r.Excluded[0], "1 exclusion details omitted") {
		t.Fatalf("state %q, unchecked %+v, excluded %q", r.State, r.Unchecked, r.Excluded)
	}
}

func TestExtractorCannotSupplyASummaryRow(t *testing.T) {
	r := derive(t, nil, func(iface.Request) (iface.Outcome, error) {
		return iface.Outcome{Unchecked: []iface.NotDerived{{Scope: iface.ScopeSummary, Subject: "…", Reason: "2 scope details omitted"}}}, nil
	})
	if r.State != "failed" {
		t.Fatalf("want failed for an extractor summary row, got %+v", r)
	}
}

func TestResultReturnedAfterDeadlineIsRejected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
			if !req.Emit("a", []iface.Extracted{{Package: "a", Name: "A"}}) {
				t.Error("refused a package before the deadline")
			}
			time.Sleep(121 * time.Second)
			return iface.Outcome{}, nil
		})
		if r.State != iface.StateUnavailable || r.All != 0 || len(r.Unchecked) != 1 || !strings.Contains(r.Unchecked[0].Reason, "did not finish within 2m0s") {
			t.Fatalf("want the late result replaced by a timeout, got %+v", r)
		}
	})
}

func TestReportBytes(t *testing.T) {
	r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
		for i := range 200 {
			pkg := fmt.Sprintf("p%03d", i)
			if !req.Emit(pkg, []iface.Extracted{{Package: pkg, Name: "A", Messages: []string{strings.Repeat("x", 180000)}}}) {
				break
			}
		}
		return iface.Outcome{}, nil
	})
	if r.State != "partial" || r.Compared < 2 || r.Compared >= 100 || !strings.Contains(r.Unchecked[0].Reason, "16 MiB") {
		t.Fatalf("compared %d, unchecked %v", r.Compared, r.Unchecked)
	}
	for i := range r.Compared {
		p := mustPage(t, r, iface.Selection{Filter: "all", Limit: 100, Offset: i})
		if len(p.Rows) != 1 || p.Rows[0].Index != i || p.Total != r.Compared {
			t.Fatalf("page %+v", p)
		}
	}
}

func TestUncheckedGitBytes(t *testing.T) {
	r := derive(t, nil, func(iface.Request) (iface.Outcome, error) {
		return iface.Outcome{Unchecked: []iface.NotDerived{{Scope: iface.ScopeDirectory, Subject: "bad\xff", Reason: "old: cannot read bad\xff"}}}, nil
	})
	if len(r.Unchecked) != 1 || r.Unchecked[0].Subject != `bad\xff` || r.Unchecked[0].Reason != `old: cannot read bad\xff` {
		t.Fatalf("want the original bytes displayed unambiguously, got %+v", r.Unchecked)
	}
}

func TestCancelledComparisonDiscardsCompletedPackages(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	x := comparison(func(req iface.Request) (iface.Outcome, error) {
		req.Emit("p", []iface.Extracted{{Package: "p", Name: "Published"}})
		cancel()
		if req.Emit("q", nil) {
			t.Error("accepted a package after cancellation")
		}
		return iface.Outcome{}, nil
	})
	r := iface.Derive(ctx, x, iface.Request{Dirs: []string{"p", "q"}}, placer{}, []iface.Entry{{Name: "seed"}})
	if r.State != iface.StateFailed || !strings.Contains(r.Error, context.Canceled.Error()) || r.Compared != 0 || len(r.Symbols) != 0 || r.AgentCount() != 1 {
		t.Fatalf("cancelled comparison leaked results: %+v", r)
	}
}

func TestInvalidExtractorScopeIsNeverPublished(t *testing.T) {
	for _, out := range []iface.Outcome{
		{Unchecked: []iface.NotDerived{{Scope: iface.ScopeDirectory, Subject: ".", Reason: "\n"}}},
		{Unchecked: []iface.NotDerived{{Scope: iface.ScopePackage, Reason: "missing"}}},
		{Excluded: []string{""}},
	} {
		r := derive(t, nil, func(iface.Request) (iface.Outcome, error) { return out, nil })
		if r.State != iface.StateFailed || r.Error == "" || len(r.Unchecked)+len(r.Excluded) != 0 {
			t.Fatalf("unexpected report for malformed scope: %+v", r)
		}
	}
	r := derive(t, nil, func(req iface.Request) (iface.Outcome, error) {
		req.Emit("", []iface.Extracted{{Name: "A"}})
		return iface.Outcome{}, nil
	})
	if r.State != iface.StateFailed || r.Error == "" || len(r.Symbols) != 0 {
		t.Fatalf("unexpected report for empty package: %+v", r)
	}
}
