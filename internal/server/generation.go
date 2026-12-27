package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
)

// generation is one snapshot the review is served from and what the server derived from it. A
// refresh that gives another draft key or another file list replaces it with the next id; one with
// the same draft key and the same file list (source.Snapshot.SameFiles) keeps the id and the facts,
// so clients showing it keep working.
type generation struct {
	// checked is when the last change check ended; logged is set once a failed check was logged.
	// Both are guarded by Server.probeMu.
	checked time.Time
	snap    *source.Snapshot
	// prior is snap's round facts, from Config.Ledger and the draft's outdated viewed marks when the
	// generation id was first made.
	prior *round.Prior
	// commented reports, by file index, which files had a comment or an earlier comment when the
	// generation was made.
	commented []bool
	reads     *reads         // shared with the generation a refresh keeps the files of
	moved     []review.Moved // the comments the refresh that made this generation moved
	id        uint64
	changed   atomic.Bool // sticky: once the change under review changed, it stays changed
	logged    bool
}

// bound serves h for the current generation, if the request names it. Holding refreshMu shared,
// no refresh runs until h returns.
func (s *Server) bound(h func(http.ResponseWriter, *http.Request, *generation)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.refreshMu.RLock()
		defer s.refreshMu.RUnlock()
		g := s.gen.Load()
		if !s.sameGeneration(w, r, g) {
			return
		}
		h(w, r, g)
	}
}

// asking serves h, which asks a language server, for the generation the client names. A server can take
// minutes, so neither a refresh nor the file slots wait for it: h has a slot of its own and can answer about
// a generation that a refresh replaced, whose snapshot still reads.
func (s *Server) asking(h func(http.ResponseWriter, *http.Request, *generation)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g := s.gen.Load()
		if !s.sameGeneration(w, r, g) {
			return
		}
		select {
		case s.questions <- struct{}{}:
			defer func() { <-s.questions }()
			h(w, r, g)
		case <-r.Context().Done():
			s.fail(w, r, fmt.Errorf("wait for a language server: %w", context.Cause(r.Context())))
		}
	}
}

// loading serves h, the session document, for the current generation: a client loads whichever is
// current, so it names none.
func (s *Server) loading(h func(http.ResponseWriter, *http.Request, *generation)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.refreshMu.RLock()
		defer s.refreshMu.RUnlock()
		h(w, r, s.gen.Load())
	}
}

// draftOnly adapts a handler that uses the session but no generation's facts to bound.
func draftOnly(h http.HandlerFunc) func(http.ResponseWriter, *http.Request, *generation) {
	return func(w http.ResponseWriter, r *http.Request, _ *generation) { h(w, r) }
}

// sameGeneration reports whether r names g. Otherwise it replies: 400 when r names none, 409 with
// the current generation when r names another.
func (s *Server) sameGeneration(w http.ResponseWriter, r *http.Request, g *generation) bool {
	v := r.Header.Get(reviewapi.GenerationHeader)
	if v == "" {
		http.Error(w, "send "+reviewapi.GenerationHeader+", the generation the client shows", http.StatusBadRequest)
		return false
	}
	if id, err := strconv.ParseUint(v, 10, 64); err == nil && id == g.id {
		return true
	}
	stale(w, g.id)
	return false
}

func stale(w http.ResponseWriter, current uint64) {
	w.Header().Set(reviewapi.GenerationHeader, strconv.FormatUint(current, 10))
	http.Error(w, "the review moved to a new snapshot; reload", http.StatusConflict)
}

func toMovedJSON(moved []review.Moved) []reviewapi.Moved {
	out := make([]reviewapi.Moved, len(moved))
	for k, m := range moved {
		out[k] = reviewapi.Moved{ID: m.ID, From: toTargetJSON(m.From), To: toTargetJSON(m.To)}
	}
	return out
}

// postRefresh takes a new snapshot of the same source and carries the draft over (REQ-SES-013).
// It holds refreshMu exclusively, so it waits for the bound requests in progress and holds new
// ones until the new generation is current. Its own request names the generation it refreshes, so
// two clients refresh once.
func (s *Server) postRefresh(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Refresh == nil {
		http.Error(w, "this review cannot be refreshed", http.StatusNotImplemented)
		return
	}
	s.refreshMu.Lock()
	old := s.gen.Load()
	if !s.sameGeneration(w, r, old) {
		s.refreshMu.Unlock()
		return
	}
	res, err := s.cfg.Refresh(r.Context())
	if err != nil {
		s.refreshMu.Unlock()
		s.fail(w, r, err)
		return
	}
	snap := res.Snapshot
	var next *generation
	if res.Unchanged {
		// The same draft key and the same files (SameFiles): the same indexes and facts. The check starts again on the new snapshot.
		next = s.newGeneration(old.id, snap, old.prior.On(snap), old.reads, old.moved)
	} else {
		next = s.newGeneration(old.id+1, snap, s.newPrior(snap), s.newReads(snap), res.Moved)
		s.startReads(next) //nolint:contextcheck // The reads outlive the request, under Run's context.
	}
	s.gen.Store(next)
	s.arranged.Add(1)
	s.refreshMu.Unlock()
	if !res.Unchanged {
		old.reads.stop()
	}
	s.writeJSON(w, reviewapi.Refresh{Unchanged: res.Unchanged, Generation: next.id, Moved: toMovedJSON(res.Moved)})
}

// checkChanged runs g's change check unless one is running, a refresh is, g is no longer current,
// g already changed, or the last check ended less than checkInterval ago (REQ-SES-014). A failed
// check counts as a check, so a broken repository costs one git run per interval; it is logged
// once per generation.
func (s *Server) checkChanged(ctx context.Context, g *generation) {
	if g.changed.Load() || !s.probeMu.TryLock() {
		return
	}
	defer s.probeMu.Unlock()
	if !s.refreshMu.TryRLock() {
		return
	}
	defer s.refreshMu.RUnlock()
	if s.gen.Load() != g || (!g.checked.IsZero() && time.Since(g.checked) < s.checkInterval) {
		return
	}
	changed, err := g.snap.Changed(ctx)
	if err != nil && ctx.Err() != nil {
		return // the request ended, not the check
	}
	g.checked = time.Now()
	if err != nil {
		if !g.logged {
			g.logged = true
			s.log.Warn("check whether the change under review changed", "err", err)
		}
		return
	}
	if changed {
		g.changed.Store(true)
	}
}

// factRuns owns the content-fact reads and derivations of every generation: they run under Run's
// context, and Run waits for all of them before it returns.
type factRuns struct {
	ctx     context.Context //nolint:containedctx // Run's, for reads a refresh starts.
	stop    context.CancelFunc
	wake    chan struct{}
	pending func(context.Context)
	active  context.CancelFunc
	wg      sync.WaitGroup
	mu      sync.Mutex
	served  bool
	stopped bool
}

// begin makes ctx the parent of every read; Run calls it before serving.
func (f *factRuns) begin(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped {
		return
	}
	f.ctx, f.stop = context.WithCancel(ctx)
	f.wake = make(chan struct{}, 1)
	f.wg.Go(func() { f.work(f.ctx) })
}

func (f *factRuns) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-f.wake:
			f.mu.Lock()
			run := f.pending
			f.pending = nil
			if run == nil || ctx.Err() != nil {
				f.mu.Unlock()
				continue
			}
			child, cancel := context.WithCancel(ctx)
			f.active = cancel
			f.mu.Unlock()
			run(child)
			cancel()
			f.mu.Lock()
			f.active = nil
			f.mu.Unlock()
		}
	}
}

func (f *factRuns) replace(run func(context.Context)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped || f.ctx == nil {
		return
	}
	if f.active != nil {
		f.active()
	}
	f.pending = run
	if f.served && run != nil {
		f.notify()
	}
}

func (f *factRuns) sessionServed() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.served && f.pending != nil {
		f.notify()
	}
	f.served = true
}

func (f *factRuns) notify() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// start runs read and returns what cancels it and waits for it to end. After cancel it starts
// nothing: the session is ending and nobody reads the facts. Before begin, as when tests serve
// the handler without Run, it starts nothing either.
func (f *factRuns) start(read func(context.Context)) (stop func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped || f.ctx == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(f.ctx)
	done := make(chan struct{})
	f.wg.Go(func() {
		defer close(done)
		read(ctx)
	})
	return func() {
		cancel()
		<-done
	}
}

// cancel ends every read and stops new ones starting.
func (f *factRuns) cancel() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
	if f.stop != nil {
		f.stop()
	}
}

// end cancels every read and waits for them to end.
func (f *factRuns) end() {
	f.cancel()
	f.wg.Wait()
}

// reads is what the server reads from a generation's snapshot once it is served: the content
// facts, the derived interface changes and the package graph. A refresh that keeps the files keeps them, whole.
type reads struct {
	facts    *contentFacts
	derived  *derivation
	packages *packageGraph
	stop     func()
}

func (s *Server) newReads(snap *source.Snapshot) *reads {
	return &reads{
		facts: newContentFacts(snap, &s.arranged), packages: newPackageGraph(snap),
		derived: newDerivation(snap, s.cfg.Extractor, s.cfg.Session.InterfaceChanges()),
	}
}

func (s *Server) startReads(g *generation) {
	d, p := g.reads.derived, g.reads.packages
	var run func(context.Context)
	if d.eligible() || p.eligible() {
		run = func(ctx context.Context) {
			var wg sync.WaitGroup
			if p.eligible() {
				wg.Go(func() { p.run(ctx, g.snap, s.log) })
			}
			if d.eligible() {
				d.run(ctx, s.cfg.Extractor, g.snap)
			}
			wg.Wait()
		}
	}
	s.facts.replace(run)
	g.reads.stop = s.facts.start(func(ctx context.Context) { g.reads.facts.run(ctx, g.snap) })
}
