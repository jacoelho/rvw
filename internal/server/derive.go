package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

type derivation struct {
	report atomic.Pointer[iface.Report]
	dirs   []string
	agent  []iface.Entry
}

func newDerivation(snap *source.Snapshot, x iface.Extractor, agent []iface.Entry) *derivation {
	d := &derivation{dirs: iface.Candidates(x, snap), agent: agent}
	d.report.Store(iface.Pending(agent, d.dirs))
	return d
}

func (d *derivation) eligible() bool { return len(d.dirs) > 0 }

func (d *derivation) run(ctx context.Context, x iface.Extractor, snap *source.Snapshot) {
	req := iface.Request{Old: snap.Tree(source.SideOld), New: snap.Tree(source.SideNew), Dirs: d.dirs}
	result := iface.Derive(ctx, x, req, review.NewPlacer(snap), d.agent)
	if ctx.Err() == nil {
		d.report.Store(result)
	}
}

func selection(raw string) (iface.Selection, error) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return iface.Selection{}, err
	}
	sel := iface.Selection{Filter: iface.FilterAll, Limit: iface.MaxPageRows}
	for k, v := range q {
		if len(v) != 1 || v[0] == "" {
			return sel, fmt.Errorf("give one non-empty %s", k)
		}
		switch k {
		case "filter":
			sel.Filter = iface.Filter(v[0])
		case "package":
			sel.Package = v[0]
		case "offset", "limit", "row":
			i, e := strconv.Atoi(v[0])
			if e != nil || i < 0 {
				return sel, fmt.Errorf("invalid %s", k)
			}
			switch k {
			case "offset":
				sel.Offset = i
			case "limit":
				sel.Limit = i
			case "row":
				sel.Row = &i
			}
		default:
			return sel, fmt.Errorf("unknown parameter %q", k)
		}
	}
	return sel, nil
}

func (s *Server) getDerived(_ context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.ReportPage, error) {
	v := g.reads.derived.report.Load()
	q, err := selection(r.HTTP().URL.RawQuery)
	if err != nil {
		return reviewapi.ReportPage{}, refuse(http.StatusBadRequest, err.Error())
	}
	page, err := v.Page(q)
	if err != nil {
		return reviewapi.ReportPage{}, refuse(http.StatusBadRequest, err.Error())
	}
	out := reviewapi.ReportPage{State: reviewapi.DerivationState(v.State), Error: v.Error, Scope: v.Scope, Compared: v.Compared, Unchecked: len(v.Unchecked), Excluded: len(v.Excluded),
		Symbols: len(v.Symbols), Diagnostics: len(v.Diagnostics), Agent: v.AgentCount(), BreakingSymbols: v.BreakingSymbols, Breaking: v.Breaking, All: v.All,
		Filter: reviewapi.ReportFilter(q.Filter), Offset: q.Offset, Total: page.Total}
	for _, row := range page.Rows {
		item := reviewapi.ReportRow{Kind: reviewapi.RowKind(row.Kind), Index: row.Index, Matches: row.Matches, Different: row.Different, Scope: reviewapi.ScopeKind(row.Scope), Subject: row.Subject, Reason: row.Reason}
		if d := row.Finding; d != nil {
			item.Name, item.Package, item.Messages = d.Name, d.Package, d.Messages
			item.Status, item.Verdict = reviewapi.InterfaceStatus(d.Status), reviewapi.Verdict(d.Verdict)
			item.Old, item.New = toInterfaceRangeJSON(d.Old), toInterfaceRangeJSON(d.New)
			item.OldCause, item.NewCause = toInterfaceRangeJSON(d.OldCause), toInterfaceRangeJSON(d.NewCause)
		}
		out.Rows = append(out.Rows, item)
	}
	if next := q.Offset + len(out.Rows); next < page.Total {
		out.Next = &next
	}
	return out, nil
}

// getDerivedQuotes returns, for each d parameter, the quoted lines of derived change d's ranges in
// changed files, in request order; a range in a file the change does not touch is absent.
func (s *Server) getDerivedQuotes(ctx context.Context, g *generation, r h.Request[h.Empty]) ([]reviewapi.InterfaceQuote, error) {
	derived := g.reads.derived.report.Load().Symbols
	indexes, err := quoteIndexes(r, "d", "a derived change", len(derived))
	if err != nil {
		return nil, err
	}
	if err = s.takeSlot(ctx); err != nil {
		return nil, err
	}
	asked := make([]iface.Derived, len(indexes))
	for k, i := range indexes {
		asked[k] = derived[i]
	}
	quotes, err := review.QuoteDerived(ctx, g.snap, asked)
	if err != nil {
		return nil, err
	}
	return toInterfaceQuotesJSON(quotes), nil
}
