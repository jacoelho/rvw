package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/review"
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

type reportRow struct {
	Old       *interfaceRangeJSON `json:"old,omitzero"`
	New       *interfaceRangeJSON `json:"new,omitzero"`
	OldCause  *interfaceRangeJSON `json:"old_cause,omitzero"`
	NewCause  *interfaceRangeJSON `json:"new_cause,omitzero"`
	Kind      iface.RowKind       `json:"kind"`
	Package   string              `json:"package,omitzero"`
	Scope     iface.ScopeKind     `json:"scope,omitzero"`
	Subject   string              `json:"subject,omitzero"`
	Reason    string              `json:"reason,omitzero"`
	Name      string              `json:"name,omitzero"`
	Status    iface.Status        `json:"status,omitzero"`
	Verdict   iface.Verdict       `json:"verdict,omitzero"`
	Messages  []string            `json:"messages"`
	Index     int                 `json:"index"`
	Matches   int                 `json:"matches"`
	Different bool                `json:"different"`
}

type reportPage struct {
	Next            *int         `json:"next"`
	State           iface.State  `json:"state"`
	Error           string       `json:"error,omitzero"`
	Scope           string       `json:"scope"`
	Filter          iface.Filter `json:"filter"`
	Rows            []reportRow  `json:"rows"`
	Compared        int          `json:"compared"`
	Unchecked       int          `json:"unchecked"`
	Excluded        int          `json:"excluded"`
	Symbols         int          `json:"symbols"`
	Diagnostics     int          `json:"diagnostics"`
	Agent           int          `json:"agent"`
	BreakingSymbols int          `json:"breaking_symbols"`
	Breaking        int          `json:"breaking"`
	All             int          `json:"all"`
	Offset          int          `json:"offset"`
	Total           int          `json:"total"`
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

func (s *Server) getDerived(w http.ResponseWriter, r *http.Request, g *generation) {
	v := g.reads.derived.report.Load()
	q, err := selection(r.URL.RawQuery)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	page, err := v.Page(q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out := reportPage{State: v.State, Error: v.Error, Scope: v.Scope, Compared: v.Compared, Unchecked: len(v.Unchecked), Excluded: len(v.Excluded),
		Symbols: len(v.Symbols), Diagnostics: len(v.Diagnostics), Agent: v.AgentCount(), BreakingSymbols: v.BreakingSymbols, Breaking: v.Breaking, All: v.All,
		Filter: q.Filter, Offset: q.Offset, Total: page.Total}
	for _, row := range page.Rows {
		item := reportRow{Kind: row.Kind, Index: row.Index, Matches: row.Matches, Different: row.Different, Scope: row.Scope, Subject: row.Subject, Reason: row.Reason}
		if d := row.Finding; d != nil {
			item.Name, item.Package, item.Status, item.Verdict, item.Messages = d.Name, d.Package, d.Status, d.Verdict, d.Messages
			item.Old, item.New = toInterfaceRangeJSON(d.Old), toInterfaceRangeJSON(d.New)
			item.OldCause, item.NewCause = toInterfaceRangeJSON(d.OldCause), toInterfaceRangeJSON(d.NewCause)
		}
		out.Rows = append(out.Rows, item)
	}
	if next := q.Offset + len(out.Rows); next < page.Total {
		out.Next = &next
	}
	s.writeJSON(w, out)
}

// getDerivedQuotes returns, for each d parameter, the quoted lines of derived change d's ranges in
// changed files, in request order; a range in a file the change does not touch is absent.
func (s *Server) getDerivedQuotes(w http.ResponseWriter, r *http.Request, g *generation) {
	params := r.URL.Query()["d"]
	if len(params) == 0 || len(params) > maxQuoteIDs {
		http.Error(w, fmt.Sprintf("give 1 to %d d parameters", maxQuoteIDs), http.StatusBadRequest)
		return
	}
	derived := g.reads.derived.report.Load().Symbols
	asked := make([]iface.Derived, 0, len(params))
	for _, p := range params {
		k, err := strconv.Atoi(p)
		if err != nil || k < 0 || k >= len(derived) {
			http.Error(w, fmt.Sprintf("d %q is not a derived change index", p), http.StatusBadRequest)
			return
		}
		asked = append(asked, derived[k])
	}
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	quotes, err := review.QuoteDerived(r.Context(), g.snap, asked)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]interfaceQuoteJSON, len(quotes))
	for k, q := range quotes {
		out[k] = interfaceQuoteJSON{Old: toQuoteJSON(q.Old), New: toQuoteJSON(q.New)}
	}
	s.writeJSON(w, out)
}
