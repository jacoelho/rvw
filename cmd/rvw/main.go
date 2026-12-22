//go:build darwin

// Command rvw is the human checkpoint in an agent loop: it serves a review UI for one change and
// prints the human's review on stdout when they finish.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jacoelho/rvw/internal/language/go/interfaces"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/server"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/web"
)

// Exit statuses.
const (
	exitOK        = 0
	exitFailure   = 1
	exitUsage     = 2
	exitCancelled = 3
	// exitPageClosed: the review page was closed; the saved draft is kept (REQ-SES-012).
	exitPageClosed = 4
	exitSIGINT     = 130
	exitSIGTERM    = 143
)

const openTimeout = 10 * time.Second

// recordTimeout bounds recording a round after delivery: the ledger lock wait and the git calls
// that keep and prune retention refs.
const recordTimeout = 10 * time.Second

func main() {
	if code, active := interfaces.RunWorker(); active {
		os.Exit(code)
	}
	// Without this, a write to a closed stdout pipe kills the process before deliver can report
	// the failure and keep the draft.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	notes := &held{w: stderr, limit: notesKept}
	msg := newLogger(notes)
	cmd, err := parseArgs(args)
	if err != nil {
		msg.Error("invalid command line", "err", err)
		// Usage help is plain text after the record; the exit status says the command line was
		// invalid whether or not it was written.
		if _, werr := io.WriteString(stderr, "\n"+usage); werr != nil {
			msg.Error("write usage help", "err", werr)
		}
		return exitUsage
	}
	if cmd.mode == modeHelp {
		if _, werr := io.WriteString(stderr, usage); werr != nil {
			msg.Error("write usage help", "err", werr)
			return exitFailure
		}
		return exitOK
	}

	// Signals cancel the session context; the received signal decides the exit status. The buffer
	// holds two, so a second signal that arrives before the first is read is not dropped (Q-45).
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := make(chan struct{})
	defer close(stop)
	// current is the running review, once its server exists. It is never cleared, so a second
	// signal after a delivered review still reports the delivery.
	var current atomic.Pointer[live]
	var received os.Signal
	sigDone := make(chan struct{})
	go func() {
		select {
		case received = <-sigs:
			cancel()
			close(sigDone)
		case <-ctx.Done():
			close(sigDone)
			return
		}
		// The first signal lets a delivery in progress decide the outcome, within the server's
		// finish wait. A second signal stops rvw at once: it asks the server, which asks the session
		// (Abandon), so the exit status follows the session's own fate, reported once through live.
		// Before the server exists no finish or cancel can have run, so the first signal's status
		// holds.
		select {
		case <-sigs:
			code := signalCode(received)
			if l := current.Load(); l != nil {
				o := l.srv.Abandon()
				cause := ""
				if o == server.DeliveryFailed {
					cause = "a second signal ended the session before the review result was delivered"
				}
				if printErr := l.settlePrint(msg); printErr != nil && o == server.Finished {
					o, cause = server.DeliveryFailed, printErr.Error()
				}
				if c := l.report(msg, o, cause); c != exitInterrupted {
					code = c
				}
			}
			os.Exit(code)
		case <-stop:
		}
	}()
	signalExit := func() int {
		cancel()
		<-sigDone
		return signalCode(received)
	}

	var code int
	switch cmd.mode {
	case modeValidate:
		code = validate(ctx, msg, cmd, stdin)
	case modeAttach:
		code = attach(ctx, msg, cmd.reviewID)
	default:
		code = session(ctx, msg, notes, cmd, stdin, stdout, &current)
	}
	if code == exitInterrupted {
		return signalExit()
	}
	return code
}

func signalCode(sig os.Signal) int {
	if sig == syscall.SIGTERM {
		return exitSIGTERM
	}
	return exitSIGINT
}

// exitInterrupted is session's internal marker for an interrupted session.
const exitInterrupted = -1

// live is the running review a second signal settles. report writes the outcome to stderr once,
// whether main or the second signal gets there first, and returns the exit status.
type live struct {
	srv      *server.Server
	sess     *review.Session // its draft path follows a refresh
	terminal *startTerminal  // nil unless a person started rvw in one
	once     sync.Once
	code     int
}

// settlePrint waits until the terminal has what waited for its UI to close. Only then may the draft of a delivered
// review go. Call it once serving has ended or the session was abandoned.
func (l *live) settlePrint(msg *slog.Logger) error {
	if l.terminal != nil {
		if err := l.terminal.waitClosed(); err != nil {
			return fmt.Errorf("print the review: %w", err)
		}
	}
	if err := l.sess.ReleaseDraft(); err != nil {
		msg.Warn("delete the delivered draft", "err", err)
	}
	return nil
}

func (l *live) report(msg *slog.Logger, o server.Outcome, cause string) int {
	l.once.Do(func() {
		if cause != "" {
			msg.Error(cause)
		}
		l.code = exitFor(msg, o, l.sess.DraftPath())
	})
	return l.code
}

// resolved is what a review and a seed check both start from: the repository, the source the
// command line names, its snapshot and the seed.
type resolved struct {
	repo *source.Repo
	src  source.Source
	snap *source.Snapshot
	seed review.Seed
}

// resolve opens the repository, resolves the command line's source and reads the seed. On
// failure it closes what it opened; otherwise the caller closes the repository with closeRepo.
func resolve(ctx context.Context, msg *slog.Logger, cmd command, stdin io.Reader) (_ resolved, err error) {
	wd, err := os.Getwd()
	if err != nil {
		return resolved{}, err
	}
	repo, err := source.Open(ctx, wd)
	if err != nil {
		return resolved{}, err
	}
	defer func() {
		if err != nil {
			closeRepo(msg, repo)
		}
	}()
	src, err := resolveRequest(ctx, repo, cmd.request)
	if err != nil {
		return resolved{}, err
	}
	snap, err := repo.Resolve(ctx, msg, src)
	if err != nil {
		return resolved{}, err
	}
	action := "reviewing"
	if cmd.mode == modeValidate {
		action = "validating the seed against"
	}
	msg.LogAttrs(ctx, slog.LevelInfo, action, review.SourceAttrs(snap)...)
	var seed review.Seed
	if cmd.seedPath != "" {
		if seed, err = readSeed(cmd.seedPath, stdin); err != nil {
			return resolved{}, err
		}
	}
	return resolved{repo: repo, src: src, snap: snap, seed: seed}, nil
}

func closeRepo(msg *slog.Logger, repo *source.Repo) {
	if err := repo.Close(); err != nil {
		msg.Warn("close repository", "err", err)
	}
}

// failed reports a step that ended rvw before it served or checked anything. A signal that cut
// the step short is reported as the signal, not as the step's failure.
func failed(ctx context.Context, msg *slog.Logger, what string, err error) int {
	msg.Error(what, "err", err)
	if ctx.Err() != nil {
		return exitInterrupted
	}
	return exitFailure
}

// validate checks the seed against the source and exits without a review (REQ-CMT-015).
func validate(ctx context.Context, msg *slog.Logger, cmd command, stdin io.Reader) int {
	const failure = "cannot validate the seed"
	r, err := resolve(ctx, msg, cmd, stdin)
	if err != nil {
		return failed(ctx, msg, failure, err)
	}
	defer closeRepo(msg, r.repo)
	if err := review.ValidateSeed(ctx, r.snap, r.seed); err != nil {
		return failed(ctx, msg, failure, err)
	}
	msg.Info("the seed is valid")
	noteDraft(msg, r.snap)
	return exitOK
}

func session(ctx context.Context, msg *slog.Logger, notes *held, cmd command, stdin io.Reader, stdout io.Writer, current *atomic.Pointer[live]) int {
	fail := func(err error) int { return failed(ctx, msg, "cannot start the review", err) }
	r, err := resolve(ctx, msg, cmd, stdin)
	if err != nil {
		return fail(err)
	}
	defer closeRepo(msg, r.repo)
	repo, src, snap, seed := r.repo, r.src, r.snap, r.seed

	dir, err := review.DraftDir()
	if err != nil {
		return fail(err)
	}
	if expireErr := review.ExpireDrafts(dir, time.Now()); expireErr != nil {
		msg.Warn("expire drafts", "err", expireErr)
	}
	// A held lock fails here too; LockedError carries the other session's URL.
	store, err := review.OpenStore(dir, review.DraftKey(snap))
	if err != nil {
		return fail(err)
	}
	ledgerStore, ledger := openLedger(msg, snap)
	prior := round.NewPrior(snap, ledger)
	// The session owns the store from here, failed or not; main only records the URL in it below,
	// before serving.
	sess, opening, err := review.Start(ctx, store, snap, review.Fresh{
		Seed: seed, Viewed: prior.PresetMarks(), HideWhitespace: prior.HideWhitespace(),
	})
	if err != nil {
		return fail(err)
	}
	defer func() {
		if closeErr := sess.Close(); closeErr != nil {
			msg.Warn("close draft store", "err", closeErr)
		}
	}()
	if path, moved, reason := opening.MovedAside(); moved {
		msg.Warn("the saved draft could not be restored and was moved aside", "path", path, "reason", reason)
	} else if opening.Resumed() {
		msg.Info("resuming the saved draft", "path", sess.DraftPath())
		if seed.Len() > 0 {
			msg.Info("the seed's comments were ignored because a draft exists")
		}
		if dropped := opening.DroppedSeedPaths(); len(dropped) > 0 {
			msg.Warn("review step and diagram node paths that name no changed file were dropped", "paths", dropped)
		}
		if dropped := opening.DroppedInterfaceChanges(); len(dropped) > 0 {
			msg.Warn("interface changes whose ranges no longer hold changed lines were dropped", "names", dropped)
		}
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fail(fmt.Errorf("listen: %w", err))
	}
	token := rand.Text()
	url := server.URL(ln.Addr().String(), token)
	running := review.Running{ID: rand.Text(), URL: url, Worktree: repo.TopLevel(), Source: src.String(), Started: time.Now(), Build: buildVersion()}
	if err = store.SetRunning(running); err != nil {
		return fail(errors.Join(err, ln.Close()))
	}
	drafts := &drafts{repo: repo, sess: sess, src: src, dir: dir, running: running, msg: msg}
	var terminal *startTerminal
	if !cmd.web {
		if t, ok := findStartTerminal(notes, stdout); ok {
			terminal = t
			if isTerminal(stdout) {
				stdout = t.result
				sess.HoldDraft()
			}
		}
	}
	srv := server.New(server.Config{
		Session: sess, Ledger: ledger, Token: token, Assets: web.Assets(), Log: msg,
		Deliver:   func(r review.Result) error { return deliver(stdout, r, cmd.format) },
		Refresh:   drafts.refresh,
		Extractor: interfaces.Extractor{},
	})
	l := &live{srv: srv, sess: sess, terminal: terminal}
	current.Store(l)
	msg.Info("review at", "url", url)
	serving, stopServing := context.WithCancel(ctx)
	defer stopServing()
	opened := make(chan struct{})
	go func() {
		defer close(opened)
		o := opener{msg: msg, terminal: terminal, attached: srv.Held(), running: running, web: cmd.web}
		o.open(ctx, serving)
	}()
	outcome, err := srv.Run(ctx, ln)
	stopServing()
	<-opened
	if err != nil {
		msg.Error("serve the review", "err", err)
	}
	if printErr := l.settlePrint(msg); printErr != nil {
		return l.report(msg, server.DeliveryFailed, printErr.Error())
	}
	if outcome == server.Finished && ledgerStore != nil {
		// The result is already delivered: a ledger failure costs the next round its history,
		// never this round its result (REQ-RND-006).
		d := round.Delivered(sess.Snapshot(), sess.Draft(), time.Now())
		// Recording runs after a signal too, but bounded, so a stuck git cannot hold the exit.
		recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
		recErr := ledgerStore.Record(recCtx, repo, d)
		cancel()
		if recErr != nil {
			msg.Warn("record the review round", "err", recErr)
		}
	}
	return l.report(msg, outcome, "")
}

// drafts refreshes the session: it resolves the source again and opens the store of a new draft
// key (REQ-SES-013). The session owns every store it is given.
type drafts struct { //nolint:govet // fieldalignment: there is one
	repo    *source.Repo
	sess    *review.Session
	msg     *slog.Logger
	dir     string
	src     source.Source
	running review.Running // recorded in every store, so that another rvw can find this one
}

// refresh resolves the session's source again and moves the session to it. On failure the
// session is unchanged and what refresh opened is closed.
func (d *drafts) refresh(ctx context.Context) (review.Refreshed, error) {
	snap, err := d.repo.Resolve(ctx, d.msg, d.src)
	if err != nil {
		return review.Refreshed{}, err
	}
	opener := func(key string) (*review.Store, error) {
		st, openErr := review.OpenStore(d.dir, key)
		if openErr != nil {
			return nil, openErr
		}
		if recordErr := st.SetRunning(d.running); recordErr != nil {
			return nil, errors.Join(recordErr, st.Close())
		}
		return st, nil
	}
	res, err := d.sess.Refresh(ctx, snap, opener)
	if err != nil {
		return review.Refreshed{}, errors.Join(err, snap.Close())
	}
	if res.Unchanged {
		d.msg.Info("refreshed: nothing changed")
	} else {
		d.msg.LogAttrs(ctx, slog.LevelInfo, "refreshed", append(review.SourceAttrs(snap), slog.Int("moved", len(res.Moved)))...)
	}
	if res.MovedAside != "" {
		d.msg.Warn("a draft saved for the new snapshot was moved aside", "path", res.MovedAside)
	}
	if len(res.DroppedInterface) > 0 {
		d.msg.Warn("interface changes whose ranges no longer hold changed lines were dropped", "names", res.DroppedInterface)
	}
	if res.OldDraftErr != nil {
		d.msg.Warn("release the replaced draft", "err", res.OldDraftErr)
	}
	if err := res.OldSnapshot.Close(); err != nil {
		// The refresh happened; what it replaced is released by exit at the latest.
		d.msg.Warn("release the replaced snapshot", "err", err)
	}
	return res, nil
}

// newLogger writes rvw's records to stderr as text, one line each. Records carry no time: they are
// read as the session goes, and a timestamp would only make them harder to compare.
func newLogger(stderr io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
}

// openLedger opens and loads the worktree's review ledger. Every failure is reported and leaves the
// session without history (REQ-RND-006): the zero Ledger, and a nil store when there is none to
// record into.
func openLedger(msg *slog.Logger, snap *source.Snapshot) (*round.Store, round.Ledger) {
	dir, err := round.LedgerDir()
	if err != nil {
		msg.Warn("find the review ledger", "err", err)
		return nil, round.Ledger{}
	}
	if expireErr := round.ExpireLedgers(dir, time.Now()); expireErr != nil {
		msg.Warn("expire review ledgers", "err", expireErr)
	}
	store, err := round.OpenStore(dir, snap.CommonDir(), snap.TopLevel())
	if err != nil {
		msg.Warn("open the review ledger", "err", err)
		return nil, round.Ledger{}
	}
	l, err := store.Load(time.Now())
	if err != nil {
		msg.Warn("load the review ledger", "err", err)
	}
	return store, l
}

// noteDraft says on stderr when a review of snap would restore a saved draft, which ignores the
// seed's comments (REQ-CMT-016). It neither locks nor reads the draft.
func noteDraft(msg *slog.Logger, snap *source.Snapshot) {
	dir, err := review.DraftDir()
	if err != nil {
		msg.Warn("look for a saved draft", "err", err)
		return
	}
	path, exists, err := review.DraftExists(dir, review.DraftKey(snap))
	if err != nil {
		msg.Warn("look for a saved draft", "err", err)
		return
	}
	if exists {
		msg.Info("a saved draft exists: a review would restore it, ignore the seed's comments and drop step and diagram node paths that name no changed file and interface changes whose ranges hold no changed line", "path", path)
	}
}

// resolveRequest turns the command line's request into a source. An omitted base ref is
// origin/HEAD's target; the repository says what that is.
func resolveRequest(ctx context.Context, repo *source.Repo, req request) (source.Source, error) {
	if req.kind == requestExact {
		return req.exact, nil
	}
	ref, err := repo.OriginHead(ctx)
	if errors.Is(err, source.ErrOriginHeadUnset) {
		return source.Source{}, fmt.Errorf("%w; name a base ref: rvw branch <base-ref>", err)
	}
	if err != nil {
		return source.Source{}, err
	}
	return source.Branch(ref, req.head)
}

// exitFor reports a session's outcome on stderr and returns rvw's exit status for it.
func exitFor(msg *slog.Logger, outcome server.Outcome, draft string) int {
	switch outcome {
	case server.Finished:
		return exitOK
	case server.Cancelled:
		msg.Info("review cancelled")
		return exitCancelled
	case server.DeliveryFailed, server.Failed:
		msg.Error("the review result was not delivered; the draft is kept", "draft", draft)
		return exitFailure
	case server.Interrupted:
		msg.Info("interrupted; the draft is kept", "draft", draft)
		return exitInterrupted
	case server.PageClosed:
		msg.Info("the review page was closed; saved draft changes are kept", "draft", draft)
		return exitPageClosed
	default:
		msg.Error("internal error: unexpected outcome; the draft is kept", "outcome", int(outcome), "draft", draft)
		return exitFailure
	}
}

func readSeed(path string, stdin io.Reader) (seed review.Seed, err error) {
	if path == "-" {
		return review.ParseSeed(stdin)
	}
	f, err := os.Open(path) //nolint:gosec // G304: the user names the seed file on the command line.
	if err != nil {
		return review.Seed{}, fmt.Errorf("seed: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("seed: %w", closeErr))
		}
	}()
	return review.ParseSeed(f)
}

// deliver writes the whole result to stdout. A short or failed write is a delivery failure.
func deliver(stdout io.Writer, r review.Result, f format) error {
	var data []byte
	if f == formatJSON {
		var err error
		if data, err = review.RenderJSON(r); err != nil {
			return err
		}
	} else {
		data = review.RenderMarkdown(r)
	}
	if _, err := stdout.Write(data); err != nil {
		return fmt.Errorf("write stdout: %w", err)
	}
	if f, ok := stdout.(*os.File); ok {
		// Only a regular file can report a deferred write error; Sync on a pipe or terminal fails
		// (EBADF or EINVAL on darwin).
		info, err := f.Stat()
		if err != nil {
			return fmt.Errorf("stat stdout: %w", err)
		}
		if info.Mode().IsRegular() {
			if err := f.Sync(); err != nil {
				return fmt.Errorf("write stdout: %w", err)
			}
		}
	}
	return nil
}

// openBrowser asks macOS to open url. Failure is reported and the session keeps serving.
func openBrowser(ctx context.Context, msg *slog.Logger, url string) {
	if err := openURL(ctx, url); err != nil && ctx.Err() != context.Canceled {
		msg.Warn("could not open the browser; open the URL yourself", "url", url, "err", err)
	}
}

// openURL runs macOS's open.
func openURL(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	// G204: the executable is fixed and url is the session URL rvw built.
	cmd := exec.CommandContext(ctx, "open", url) //nolint:gosec // see above
	// A killed open's children could hold its output pipe; do not wait on them.
	cmd.WaitDelay = time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return errWithOutput(err, out)
	}
	return nil
}

func errWithOutput(err error, out []byte) error {
	if len(out) == 0 {
		return err
	}
	return fmt.Errorf("%w: %s", err, trimNL(out))
}

func trimNL(b []byte) string {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return string(b)
}
