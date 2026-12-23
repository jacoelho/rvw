// Package server serves the review UI and its JSON API on the loopback listener and turns the
// human's finish or cancel into a session outcome.
package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
)

// Outcome is how a session ended.
type Outcome int

// Outcomes.
const (
	// Finished: the result was delivered.
	Finished Outcome = iota + 1
	// DeliveryFailed: writing the result failed; the draft is kept.
	DeliveryFailed
	// Cancelled: the human cancelled; the draft is deleted.
	Cancelled
	// Interrupted: Run's context ended first; the draft is kept.
	Interrupted
	// Failed: the server stopped serving on its own; the draft is kept.
	Failed
	// PageClosed: the page sent a close notice and no page made a request within the close grace;
	// saved draft changes are kept.
	PageClosed
)

// Timeouts and limits.
const (
	maxRequestBody  = 1 << 20
	highlightBudget = 2 * time.Second
	shutdownTimeout = 5 * time.Second
	// defaultFinishWait is Config.FinishWait's default.
	defaultFinishWait = 30 * time.Second
	// defaultCloseGrace is Config.CloseGrace's default (REQ-SES-012).
	defaultCloseGrace = 10 * time.Second
	// minCloseGrace keeps the status interval, half the grace in whole milliseconds, at least
	// 1 ms; the UI rejects a session document with a smaller status_interval_ms.
	minCloseGrace = 2 * time.Millisecond
	// maxStatusInterval caps the UI's status poll; with defaultCheckInterval it keeps the change
	// notice within REQ-SES-010's 20 s.
	maxStatusInterval = 4 * time.Second
	// defaultCheckInterval is Config.CheckInterval's default (REQ-SES-014).
	defaultCheckInterval = 10 * time.Second
	readHeaderTimout     = 10 * time.Second
	// fileSlots bounds file and context requests in flight. Each holds a file's content, patch
	// and rendered rows, so this bounds the server's memory to a fixed number of files.
	fileSlots = 2
)

// Config is what a server needs. The server reviews Session's snapshot. Deliver writes the review
// result to the agent; it is called at most once, after the session has ended and before the finish
// request is answered.
type Config struct {
	Assets    fs.FS
	Extractor iface.Extractor
	Session   *review.Session
	Deliver   func(review.Result) error
	// Refresh moves Session to a new snapshot of the same source (REQ-SES-013) and releases what
	// it replaced before returning; the server reads Snapshot, Unchanged and Moved. Nil refuses refreshes.
	Refresh func(context.Context) (review.Refreshed, error)
	Log     *slog.Logger // nil discards
	Token   string
	// Ledger is the worktree's review ledger, from which the server derives the round facts of
	// Session's snapshot; the zero Ledger means no earlier review.
	Ledger round.Ledger
	// FinishWait bounds how long Run, told to stop, waits for a delivery in progress; zero means
	// 30 seconds.
	FinishWait time.Duration
	// CloseGrace is how long Run waits after a page's close notice for any page's request before
	// it ends the session as PageClosed; zero means 10 seconds. The status interval the UI is told
	// to poll at is derived from it. Non-zero values exist for tests and must be at least 2 ms;
	// New panics on a smaller or negative value.
	CloseGrace time.Duration
	// CheckInterval is the least time between two change checks (REQ-SES-014); zero means 10
	// seconds.
	CheckInterval time.Duration
}

// Server is one session's HTTP server.
type Server struct {
	ended chan Outcome
	slots chan struct{} // see fileSlots
	// gen is the current generation; only postRefresh stores it, holding refreshMu.
	gen      atomic.Pointer[generation]
	log      *slog.Logger // cfg.Log, or a discarding logger
	presence *presence
	facts    *factRuns
	cfg      Config
	// refreshMu orders refreshes against the requests bound to a generation: they hold it shared,
	// a refresh exclusively, so no bound request sees two snapshots (Q-57).
	refreshMu sync.RWMutex
	// probeMu runs one change check at a time; it also guards every generation's check fields.
	probeMu       sync.Mutex
	checkInterval time.Duration
	// statusInterval is how often the UI polls the status. Half the close grace, so a sibling
	// page's poll falls within the grace, and at most maxStatusInterval.
	statusInterval time.Duration
	endOnce        sync.Once
	// pageClosed is set before Run ends the session because the page closed, so Abandon reports
	// PageClosed rather than Interrupted for the session's interrupted fate.
	pageClosed atomic.Bool
	// arranged is the status reply's arrangement counter. Raise it only after the change is
	// visible to readers: a client that loads the old rows at the new count never asks again.
	arranged atomic.Uint64
}

// New returns a server for cfg. It panics if cfg.CloseGrace is non-zero and below 2 ms.
func New(cfg Config) *Server {
	snap := cfg.Session.Snapshot()
	grace := cfg.CloseGrace
	if grace == 0 {
		grace = defaultCloseGrace
	}
	if grace < minCloseGrace {
		panic(fmt.Sprintf("server: CloseGrace %v is below %v", grace, minCloseGrace))
	}
	logger := cfg.Log
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	check := cfg.CheckInterval
	if check == 0 {
		check = defaultCheckInterval
	}
	s := &Server{
		cfg: cfg, log: logger, facts: &factRuns{},
		ended: make(chan Outcome, 1),
		slots: make(chan struct{}, fileSlots), presence: newPresence(grace),
		statusInterval: min(maxStatusInterval, grace/2), checkInterval: check,
	}
	s.gen.Store(s.newGeneration(1, snap, s.newReads(snap), nil))
	return s
}

// Run serves on ln until the human finishes or cancels, the page closes, or ctx ends. It returns
// after the final response has been written and the server has shut down.
func (s *Server) Run(ctx context.Context, ln net.Listener) (Outcome, error) {
	defer s.presence.stop()
	// Requests end with the session: a signal or the session's outcome cancels file, context and
	// result requests still running, so Shutdown does not wait on their git work. A finish detaches
	// its delivery from this context.
	reqCtx, stopRequests := context.WithCancel(ctx)
	defer stopRequests()
	srv := &http.Server{
		Handler:           s.handler(ln.Addr().String()),
		ReadHeaderTimeout: readHeaderTimout,
		BaseContext:       func(net.Listener) context.Context { return reqCtx },
	}
	// The content reads end before Run returns, so no git process outlives the session.
	s.facts.begin(ctx)
	defer s.facts.end()
	s.startReads(s.gen.Load()) //nolint:contextcheck // factRuns holds Run's context from begin.

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	// settle ends the session with o unless a finish reached delivery or a cancel has run; then
	// that outcome decides. A delivery that does not complete within the finish wait, such as a
	// write to a pipe nobody reads, is given up through Abandon and is a delivery failure: part of
	// the result may already be on stdout, so it can count neither as interrupted nor as failed
	// before delivery. Abandon makes the session agree: if the write later completes, Finish still
	// reports it undelivered and keeps the draft, so Run's outcome, the finish reply and the draft
	// never disagree. A delivery that completed just as the wait ran out is Finished.
	finishWait := s.cfg.FinishWait
	if finishWait == 0 {
		finishWait = defaultFinishWait
	}
	settle := func(o Outcome) Outcome {
		switch s.cfg.Session.End() {
		case review.EndedByCancel:
			return Cancelled
		case review.EndedByFinish:
			select {
			case o = <-s.ended:
				return o
			case <-time.After(finishWait):
				return s.Abandon()
			}
		default:
			return o
		}
	}
	var outcome Outcome
	var runErr error
	select {
	case outcome = <-s.ended:
	case err := <-serveErr:
		outcome, runErr = settle(Failed), fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		outcome = settle(Interrupted)
	case <-s.presence.gone:
		// Set before settle ends the session, so a concurrent Abandon agrees with this outcome.
		s.pageClosed.Store(true)
		outcome = settle(PageClosed)
	}
	stopRequests()
	s.facts.cancel()
	shutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		return outcome, errors.Join(runErr, fmt.Errorf("shut down the review server: %w", err), srv.Close())
	}
	return outcome, runErr
}

// Held is closed once a client has held a presence connection, as the terminal UI does while it runs.
func (s *Server) Held() <-chan struct{} { return s.presence.first }

// Abandon ends the session now, giving up on any delivery in progress, and returns the session's
// outcome: Finished, DeliveryFailed, Cancelled, PageClosed when Run ended the session because the
// page closed, or Interrupted. It is safe to call concurrently with Run and handlers, is
// idempotent and never waits for background reads or HTTP shutdown. Run owns the join.
func (s *Server) Abandon() Outcome {
	s.facts.cancel()
	switch s.cfg.Session.Abandon() {
	case review.FateDelivered:
		return Finished
	case review.FateUndelivered:
		return DeliveryFailed
	case review.FateCancelled:
		return Cancelled
	case review.FateInterrupted:
	}
	if s.pageClosed.Load() {
		return PageClosed
	}
	return Interrupted
}

// acquire takes a file slot, or returns why it could not before ctx ended. Every handler that runs
// git holds a slot while it does, with three exceptions: Finish, which the session phase serialises
// and whose delivery must not wait behind UI reads; a refresh, which runs alone; and the change
// check, which runs one at a time and at most once per check interval.
func (s *Server) acquire(ctx context.Context) error {
	select {
	case s.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for a file slot: %w", context.Cause(ctx))
	}
}

func (s *Server) release() { <-s.slots }

func (s *Server) end(o Outcome) {
	s.endOnce.Do(func() { s.ended <- o })
}

// URL returns the review URL for a listener address, with the token in the fragment.
func URL(addr, token string) string {
	return "http://" + addr + "/#token=" + token
}

// handler returns the HTTP handler for a listener bound to addr (host:port).
func (s *Server) handler(addr string) http.Handler {
	api := http.NewServeMux()
	// Requests that read a generation's file indexes or facts, or write the draft, are bound to the
	// generation the page shows; the session document is the current one's. Status, cancel,
	// presence and the close notice are not: they work while a refresh runs and from a page showing any generation.
	api.HandleFunc("GET /api/session", s.loading(s.getSession))
	api.HandleFunc("GET /api/draft", s.bound(draftOnly(s.getDraft)))
	api.HandleFunc("GET /api/arrangement", s.bound(s.getArrangement))
	api.HandleFunc("GET /api/files", s.bound(s.getFiles))
	api.HandleFunc("GET /api/file", s.bound(s.getFile))
	api.HandleFunc("GET /api/file/context", s.bound(s.getContext))
	api.HandleFunc("GET /api/quotes", s.bound(draftOnly(s.getQuotes)))
	api.HandleFunc("GET /api/interface/quotes", s.bound(draftOnly(s.getInterfaceQuotes)))
	api.HandleFunc("GET /api/interface/derived", s.bound(s.getDerived))
	api.HandleFunc("GET /api/interface/derived/quotes", s.bound(s.getDerivedQuotes))
	api.HandleFunc("GET /api/packages", s.bound(s.getPackages))
	api.HandleFunc("GET /api/search", s.bound(s.getSearch))
	api.HandleFunc("PUT /api/comments/{id}", s.bound(draftOnly(s.putComment)))
	api.HandleFunc("DELETE /api/comments/{id}", s.bound(draftOnly(s.deleteComment)))
	api.HandleFunc("POST /api/comments/delete", s.bound(draftOnly(s.deleteComments)))
	api.HandleFunc("PUT /api/viewed", s.bound(s.putViewed))
	api.HandleFunc("PUT /api/hide-whitespace", s.bound(draftOnly(s.putHideWhitespace)))
	api.HandleFunc("POST /api/earlier/{eid}/copy", s.bound(s.postEarlierCopy))
	api.HandleFunc("PUT /api/summary", s.bound(draftOnly(s.putSummary)))
	api.HandleFunc("GET /api/result.md", s.bound(draftOnly(s.getResult)))
	api.HandleFunc("POST /api/finish", s.bound(draftOnly(s.postFinish)))
	api.HandleFunc("POST /api/refresh", s.postRefresh)
	api.HandleFunc("POST /api/cancel", s.postCancel)
	api.HandleFunc("GET /api/status", s.getStatus)
	api.HandleFunc("GET /api/presence", s.getPresence)
	api.HandleFunc("POST /api/page-closed", s.postPageClosed)

	assets := http.FileServerFS(s.cfg.Assets)
	// Check never calls a deny handler, so none is set. Q-44 explains the order of the checks.
	cop := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w.Header())
		// DNS rebinding: a page on another name resolved to the loopback address passes the
		// cross-origin check, whose Origin comparison is against this very Host header.
		if r.Host != addr {
			http.Error(w, "unexpected Host", http.StatusMisdirectedRequest)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			assets.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if !s.authorized(r) {
			http.Error(w, "missing or wrong session token", http.StatusUnauthorized)
			return
		}
		if err := cop.Check(r); err != nil {
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}
		page, err := parsePageID(r.Header.Get(reviewapi.PageHeader))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// A request that passed the checks shows its page is still there, unless that page sent a
		// close notice; the notice itself too: its handler then starts the grace.
		s.presence.seen(page)
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
		api.ServeHTTP(w, r)
	})
}

func (s *Server) authorized(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && s.cfg.Token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) == 1
}

// csp allows scripts, styles and connections only from the UI's own origin.
const csp = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func setSecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

// contentFacts owns the facts read from file contents after the UI is served, not before: which Go
// files are generated, line counts, and which files are whitespace-only (REQ-DIFF-013). The
// whitespace-only marks are published whole, once their read ends. The first two reads run at once,
// but no count is published before the marks: until they land, counts wait in held, so a generated
// file's count is never published and a client at cursor 0 gets the marks before any count.
type contentFacts struct {
	arranged  *atomic.Uint64 // raised once marks land
	genErr    string
	countErr  string
	vendored  []bool // by file index; set before either read starts
	gen       []bool // by file index once genDone; nil when the read failed
	generated []int  // file indexes, ascending
	counts    []fileCount
	held      []fileCount // counts found before genDone; at most one per file
	wsErr     string
	ws        []int // whitespace-only file indexes, ascending; published once wsDone
	mu        sync.Mutex
	wsDone    bool
	genDone   bool
	countDone bool
}

type fileCount struct {
	i int
	c source.LineCount
}

// factsView is what one status request reads from contentFacts.
type factsView struct {
	genErr, countErr, wsErr string
	generated               []int
	counts                  []fileCount
	ws                      []int
	next                    int
	genDone                 bool
	countDone               bool
	wsDone                  bool
}

// newContentFacts returns the facts for files, with no read started.
func newContentFacts(snap *source.Snapshot, arranged *atomic.Uint64) *contentFacts {
	vendored := make([]bool, snap.FileCount())
	for i := range vendored {
		vendored[i] = snap.VendoredDir(i) != ""
	}
	return &contentFacts{vendored: vendored, arranged: arranged}
}

// markWhitespace publishes the whitespace-only files whole: a failed read (err set) publishes none,
// with the error, as mark does for generated marks.
func (c *contentFacts) markWhitespace(found []int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.wsDone = true
	if err != nil {
		c.wsErr = err.Error()
		return
	}
	c.ws = found
	c.arranged.Add(1)
}

// marks returns the generated and the whitespace-only files whose marks have landed.
func (c *contentFacts) marks() (generated, whitespace []int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.generated, c.ws
}

// run reads the facts and returns when every read has ended; cancelling ctx ends them.
func (c *contentFacts) run(ctx context.Context, snap *source.Snapshot) {
	var wg sync.WaitGroup
	wsDone := make(chan struct{})
	go func() {
		defer close(wsDone)
		var found []int
		err := snap.WhitespaceOnlyFiles(ctx, func(i int) { found = append(found, i) })
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		c.markWhitespace(found, err)
	}()
	defer func() { <-wsDone }()
	wg.Go(func() {
		gen, err := snap.GoGenerated(ctx)
		if errors.Is(ctx.Err(), context.Canceled) {
			return // the session ended; nobody reads the facts
		}
		c.mark(gen, err)
	})
	err := snap.NumStat(ctx, c.count)
	// countDone waits for the marks: held counts are published only then.
	wg.Wait()
	if errors.Is(ctx.Err(), context.Canceled) {
		err = nil
	}
	c.finishCounts(err)
}

// mark records the generated marks and publishes the counts held for them. A failed read (err
// set, gen nil) marks nothing, so every file that is not vendored is then counted.
func (c *contentFacts) mark(gen []bool, err error) {
	var marks []int
	for i, g := range gen {
		if g {
			marks = append(marks, i)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen, c.generated, c.genDone = gen, marks, true
	c.arranged.Add(1)
	if err != nil {
		c.genErr = err.Error()
	}
	for _, fc := range c.held {
		c.publish(fc)
	}
	c.held = nil
}

// count records file i's line count: held until the marks land, then published unless the file
// gets none.
func (c *contentFacts) count(i int, lc source.LineCount) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.genDone {
		c.held = append(c.held, fileCount{i, lc})
		return
	}
	c.publish(fileCount{i, lc})
}

// finishCounts records that the count read ended, with err if it failed. The caller has waited
// for the marks.
func (c *contentFacts) finishCounts(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.countDone = true
	if err != nil {
		c.countErr = err.Error()
	}
}

// publish appends fc unless its file gets no count: vendored and generated files. NumStat still
// computes their counts: restricting its pathspecs would change which renames Git detects. The
// caller holds mu, after genDone.
func (c *contentFacts) publish(fc fileCount) {
	if c.vendored[fc.i] || (c.gen != nil && c.gen[fc.i]) {
		return
	}
	c.counts = append(c.counts, fc)
}

type wsMarks uint8

const (
	wsMarksWanted wsMarks = iota
	wsMarksHeld
)

// since returns the counts after cursor from, and the whitespace-only marks unless the client
// holds them. The generated marks belong to the stream's start: they and genDone are
// returned only for from 0. Every count is published after the marks, so a
// client whose cursor moved past 0 already holds them, and one at 0 never sees genDone without
// them. One lock makes each view a consistent snapshot.
func (c *contentFacts) since(from int, marks wsMarks) factsView {
	c.mu.Lock()
	defer c.mu.Unlock()
	from = min(max(from, 0), len(c.counts))
	v := factsView{
		counts: append([]fileCount(nil), c.counts[from:]...), next: len(c.counts),
		countDone: c.countDone, countErr: c.countErr,
	}
	if from == 0 {
		v.generated, v.genDone, v.genErr = c.generated, c.genDone, c.genErr
	}
	if marks == wsMarksWanted {
		v.ws, v.wsDone, v.wsErr = c.ws, c.wsDone, c.wsErr
	}
	return v
}
