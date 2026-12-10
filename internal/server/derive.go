package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/source"
)

// deriveState is how far a generation's derivation is.
type deriveState uint8

const (
	deriveRunning deriveState = iota
	deriveDone
	deriveFailed
)

func (s deriveState) String() string {
	switch s {
	case deriveDone:
		return "done"
	case deriveFailed:
		return "failed"
	default:
		return "running"
	}
}

// derivation is one generation's derived interface changes (REQ-API-001 to REQ-API-006). Its run
// publishes them once, whole.
type derivation struct {
	files      iface.Eligible // set at creation
	err        string
	derived    []iface.Derived
	notDerived []iface.NotDerived
	mu         sync.Mutex
	state      deriveState
}

// derivationView is what one request reads from a derivation.
type derivationView struct {
	err        string
	derived    []iface.Derived
	notDerived []iface.NotDerived
	state      deriveState
}

func (d *derivation) view() derivationView {
	d.mu.Lock()
	defer d.mu.Unlock()
	return derivationView{state: d.state, err: d.err, derived: d.derived, notDerived: d.notDerived}
}

func (d *derivation) publish(derived []iface.Derived, not []iface.NotDerived, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state, d.derived, d.notDerived = deriveDone, derived, not
	if err != nil {
		d.state, d.err = deriveFailed, err.Error()
	}
}

// newDerivation returns snap's derivation, done already when no file is eligible.
func newDerivation(snap *source.Snapshot, extractors iface.Extractors) *derivation {
	d := &derivation{files: extractors.Eligible(snap)}
	if d.files.Empty() {
		d.state = deriveDone
	}
	return d
}

// eligible reports whether the change has files an extractor derives (REQ-NAV-019).
func (d *derivation) eligible() bool { return !d.files.Empty() }

// run derives snap's interface changes once slot is free, and publishes them unless ctx ends
// first: then the generation is gone and nobody reads them.
func (d *derivation) run(ctx context.Context, snap *source.Snapshot, slot chan struct{}) {
	if d.files.Empty() {
		return
	}
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-slot }()
	derived, not, err := d.files.Derive(ctx, snap.Tree(source.SideOld), snap.Tree(source.SideNew), review.NewPlacer(snap))
	if ctx.Err() != nil {
		return
	}
	d.publish(derived, not, err)
}

// derivedJSON is a derived interface change (REQ-NAV-019).
type derivedJSON struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Package  string              `json:"package"`
	Name     string              `json:"name"`
	Status   string              `json:"status"`
	Impact   string              `json:"impact"`
	Messages []string            `json:"messages"`
	Old      *interfaceRangeJSON `json:"old,omitzero"`
	New      *interfaceRangeJSON `json:"new,omitzero"`
}

// interfaceRowJSON is a row of the Interface changes view: a derived change with the indexes of
// the agent's entries on it, or, without one, a single agent entry that overlaps no derived change.
type interfaceRowJSON struct {
	Derived *derivedJSON `json:"derived,omitzero"`
	Agent   []int        `json:"agent"`
	// Disagrees lists the agent entries on a derived change whose impact differs from it.
	Disagrees []int `json:"disagrees,omitzero"`
}

type notDerivedJSON struct {
	Package string `json:"package"`
	Reason  string `json:"reason"`
}

type derivationJSON struct {
	State      string             `json:"state"`
	Error      string             `json:"error,omitzero"`
	Rows       []interfaceRowJSON `json:"rows"`
	NotDerived []notDerivedJSON   `json:"not_derived"`
}

// getDerived returns the rows of the Interface changes view (REQ-NAV-019): while derivation runs,
// the agent's entries alone.
func (s *Server) getDerived(w http.ResponseWriter, _ *http.Request, g *generation) {
	v := g.reads.derived.view()
	agent := s.cfg.Session.InterfaceChanges()
	out := derivationJSON{State: v.state.String(), Error: v.err, Rows: []interfaceRowJSON{}, NotDerived: []notDerivedJSON{}}
	for _, row := range iface.Join(v.derived, agent) {
		r := interfaceRowJSON{Agent: row.Agent}
		if d := row.Derived; d != nil {
			r.Derived = &derivedJSON{
				Package: d.Package, Name: d.Name, Status: string(d.Status), Impact: string(d.Impact),
				Messages: d.Messages, Old: toInterfaceRangeJSON(d.Old), New: toInterfaceRangeJSON(d.New),
			}
			for _, j := range row.Agent {
				if iface.Disagrees(agent[j].Impact, d.Impact) {
					r.Disagrees = append(r.Disagrees, j)
				}
			}
		}
		out.Rows = append(out.Rows, r)
	}
	for _, n := range v.notDerived {
		out.NotDerived = append(out.NotDerived, notDerivedJSON(n))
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
	derived := g.reads.derived.view().derived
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
