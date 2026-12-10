package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/source"
)

// Extractor derives one language's interface changes from the two sides of a change
// (REQ-API-001 to REQ-API-006). Extract returns the changes, and the packages it could not derive
// with why; an error is a failure to read the trees or a cancelled ctx. Extract leaves nothing
// behind when it returns.
type Extractor interface {
	Extract(ctx context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error)
}

// deriveTimeout bounds one derivation (REQ-API-005).
const deriveTimeout = 120 * time.Second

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
	files      map[language.ID][]iface.File // set at creation; empty when nothing is eligible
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
func newDerivation(snap *source.Snapshot, extractors map[language.ID]Extractor) *derivation {
	d := &derivation{files: deriveFiles(snap, extractors)}
	if len(d.files) == 0 {
		d.state = deriveDone
	}
	return d
}

// eligible reports whether the change has files an extractor derives (REQ-NAV-019).
func (d *derivation) eligible() bool { return len(d.files) > 0 }

// deriveFiles is the changed files of each language an extractor derives, vendored files left out
// (REQ-API-001).
func deriveFiles(snap *source.Snapshot, extractors map[language.ID]Extractor) map[language.ID][]iface.File {
	out := map[language.ID][]iface.File{}
	for i := range snap.FileCount() {
		if snap.VendoredDir(i) != "" {
			continue
		}
		f := snap.File(i)
		langs := []language.ID{language.Of(f.OldPath), language.Of(f.NewPath)}
		slices.Sort(langs)
		for _, l := range slices.Compact(langs) {
			if _, ok := extractors[l]; ok {
				out[l] = append(out[l], iface.File{OldPath: f.OldPath, NewPath: f.NewPath})
			}
		}
	}
	return out
}

// run derives snap's interface changes once slot is free, and publishes them unless ctx ends
// first: then the generation is gone and nobody reads them.
func (d *derivation) run(ctx context.Context, snap *source.Snapshot, extractors map[language.ID]Extractor, slot chan struct{}) {
	files := d.files
	if len(files) == 0 {
		return
	}
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-slot }()
	runCtx, cancel := context.WithTimeout(ctx, deriveTimeout)
	defer cancel()
	req := iface.Request{Old: snap.Tree(source.SideOld), New: snap.Tree(source.SideNew)}
	var extracted []iface.Extracted
	var not []iface.NotDerived
	for _, l := range slices.Sorted(maps.Keys(files)) {
		req.Files = files[l]
		e, n, err := extractors[l].Extract(runCtx, req)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			d.publish(nil, timedOut(files), nil)
			return
		}
		if err != nil {
			d.publish(nil, nil, fmt.Errorf("derive %s interface changes: %w", l, err))
			return
		}
		extracted, not = append(extracted, e...), append(not, n...)
	}
	derived, err := iface.Place(runCtx, &snapPlacer{snap: snap}, extracted, review.MaxQuoteLines)
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		d.publish(nil, timedOut(files), nil)
		return
	}
	d.publish(derived, not, err)
}

// timedOut names every eligible package directory as not derived for REQ-API-005's time limit.
func timedOut(files map[language.ID][]iface.File) []iface.NotDerived {
	dirs := map[string]bool{}
	for _, fs := range files {
		for _, f := range fs {
			for _, p := range []string{f.OldPath, f.NewPath} {
				if p != "" {
					dirs[path.Dir(p)] = true
				}
			}
		}
	}
	reason := fmt.Sprintf("derivation did not finish within %v", deriveTimeout)
	out := make([]iface.NotDerived, 0, len(dirs))
	for _, d := range slices.Sorted(maps.Keys(dirs)) {
		out = append(out, iface.NotDerived{Package: d, Reason: reason})
	}
	return out
}

// snapPlacer places derived ranges in a snapshot's changed files.
type snapPlacer struct {
	snap   *source.Snapshot
	byPath [2]map[string]int // by side: path → changed file index
	facts  map[int]source.FileFacts
}

func (p *snapPlacer) ChangedFile(side source.Side, path string) (int, bool) {
	k := 0
	if side == source.SideNew {
		k = 1
	}
	if p.byPath[k] == nil {
		p.byPath[k] = map[string]int{}
		for i := range p.snap.FileCount() {
			f := p.snap.File(i)
			if q := [2]string{f.OldPath, f.NewPath}[k]; q != "" {
				p.byPath[k][q] = i
			}
		}
	}
	i, ok := p.byPath[k][path]
	return i, ok
}

func (p *snapPlacer) ChangedLines(ctx context.Context, file int, side source.Side, lines source.LineRange) ([]bool, error) {
	facts, ok := p.facts[file]
	if !ok {
		var err error
		if facts, err = p.snap.Facts(ctx, file); err != nil {
			return nil, err
		}
		if p.facts == nil {
			p.facts = map[int]source.FileFacts{}
		}
		p.facts[file] = facts
	}
	changed := make([]bool, lines.End-lines.Start+1)
	for k := range changed {
		changed[k] = facts.ChangedLines(side, source.LineRange{Start: lines.Start + k, End: lines.Start + k}) == 1
	}
	return changed, nil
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
	v := g.derived.view()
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
	derived := g.derived.view().derived
	ranges := make([]*iface.Range, 0, 2*len(params))
	for _, p := range params {
		k, err := strconv.Atoi(p)
		if err != nil || k < 0 || k >= len(derived) {
			http.Error(w, fmt.Sprintf("d %q is not a derived change index", p), http.StatusBadRequest)
			return
		}
		ranges = append(ranges, derived[k].Old, derived[k].New)
	}
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	quotes, err := quoteRanges(r.Context(), g.snap, ranges)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]interfaceQuoteJSON, len(params))
	for k := range out {
		out[k] = interfaceQuoteJSON{Old: toQuoteJSON(quotes[2*k]), New: toQuoteJSON(quotes[2*k+1])}
	}
	s.writeJSON(w, out)
}

// quoteRanges quotes each range of ranges[k] in a changed file, reading each file's side once; the
// sides are old for even k and new for odd k.
func quoteRanges(ctx context.Context, snap *source.Snapshot, ranges []*iface.Range) ([]*review.Quote, error) {
	type key struct {
		side source.Side
		file int
	}
	groups := map[key][]int{}
	var order []key
	for k, r := range ranges {
		if r == nil || r.Marks == nil {
			continue
		}
		kk := key{file: r.Marks.File, side: source.SideOld}
		if k%2 == 1 {
			kk.side = source.SideNew
		}
		if _, ok := groups[kk]; !ok {
			order = append(order, kk)
		}
		groups[kk] = append(groups[kk], k)
	}
	out := make([]*review.Quote, len(ranges))
	for _, kk := range order {
		want := make([]source.LineRange, len(groups[kk]))
		for j, k := range groups[kk] {
			want[j] = review.QuoteRange(ranges[k].Lines.Start, ranges[k].Lines.End)
		}
		lines, err := snap.Lines(ctx, kk.file, kk.side, want, review.QuoteKeep)
		if err != nil {
			return nil, fmt.Errorf("quote %s: %w", snap.File(kk.file).Path(), err)
		}
		for j, k := range groups[kk] {
			q := review.CutQuote(ranges[k].Lines.Start, ranges[k].Lines.End, lines[j])
			out[k] = &q
		}
	}
	return out, nil
}
