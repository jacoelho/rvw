package server

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
)

func toTargetJSON(t review.Target) reviewapi.Target {
	j := reviewapi.Target{Kind: reviewapi.TargetKind(t.Kind()), Path: t.Path(), Side: reviewapi.Side(t.Side())}
	switch start, end := t.Lines(); t.Kind() {
	case review.TargetLine:
		j.Line = start
	case review.TargetRange:
		j.Start, j.End = start, end
	case review.TargetReview, review.TargetFile:
	}
	return j
}

func toCommentJSON(c review.Comment) reviewapi.Comment {
	j := reviewapi.Comment{
		ID: c.ID, Version: c.Version, Author: reviewapi.Author(c.Author), Target: toTargetJSON(c.Target), Body: c.Body, Order: c.SortKey(),
		CopiedFrom: c.CopiedFrom,
	}
	if c.File >= 0 {
		j.File = &c.File
	}
	return j
}

// The wire names of source's enums. Source values carry no spelling, so an unknown value is a
// server fault reported as an error, never a guess.

func renameDetectionName(d source.RenameDetection) (reviewapi.RenameDetection, error) {
	switch d {
	case source.RenameDetectionFull:
		return reviewapi.RenameDetectionFull, nil
	case source.RenameDetectionMissingBlobs:
		return reviewapi.RenameDetectionMissingBlobs, nil
	case source.RenameDetectionLimitExceeded:
		return reviewapi.RenameDetectionLimitExceeded, nil
	default:
		return "", fmt.Errorf("unknown rename detection %d", d)
	}
}

func statusName(s source.Status) (reviewapi.FileStatus, error) {
	switch s {
	case source.StatusAdded:
		return reviewapi.FileAdded, nil
	case source.StatusDeleted:
		return reviewapi.FileDeleted, nil
	case source.StatusModified:
		return reviewapi.FileModified, nil
	case source.StatusRenamed:
		return reviewapi.FileRenamed, nil
	case source.StatusType:
		return reviewapi.FileTypeChanged, nil
	default:
		return "", fmt.Errorf("unknown file status %q", rune(s))
	}
}

func kindName(k source.FileKind) (reviewapi.FileKind, error) {
	switch k {
	case source.KindText:
		return reviewapi.KindText, nil
	case source.KindBinary:
		return reviewapi.KindBinary, nil
	case source.KindSubmodule:
		return reviewapi.KindSubmodule, nil
	case source.KindModeOnly:
		return reviewapi.KindModeOnly, nil
	case source.KindUnavailable:
		return reviewapi.KindUnavailable, nil
	default:
		return "", fmt.Errorf("unknown file kind %d", k)
	}
}

// escapedPath is how the UI is given a path that is not commentable, so control characters and
// invalid UTF-8 are shown rather than interpreted. Such a file accepts only review comments, so
// the UI never needs the raw path.
func escapedPath(p string) string {
	if p == "" {
		return p
	}
	q := strconv.Quote(p)
	return q[1 : len(q)-1]
}

// displayPath returns how the paths of f are shown to a client.
func displayPath(f source.ChangedFile) func(string) string {
	if review.CommentableFile(f) {
		return func(p string) string { return p }
	}
	return escapedPath
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request, g *generation) {
	snap := g.snap
	renames, err := renameDetectionName(snap.RenameDetection())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := reviewapi.Session{
		Source: snap.Source().String(), RenameDetection: renames,
		Files:            make([]reviewapi.File, snap.FileCount()),
		Quotes:           reviewapi.QuoteLimits{MaxLines: review.MaxQuoteLines, MaxIDs: maxQuoteIDs},
		Search:           reviewapi.SearchLimits{MinChars: source.MinSearchTextRunes, MaxBytes: source.MaxSearchTextBytes},
		StatusIntervalMs: s.statusInterval.Milliseconds(),
		Generation:       g.id, Moved: toMovedJSON(g.moved),
	}
	for i := range out.Files {
		f := snap.File(i)
		status, err := statusName(f.Status)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		display := displayPath(f)
		oldPath, newPath := display(f.OldPath), display(f.NewPath)
		// The UI keys its tree rows on the shown path, so the vendored directory is escaped like
		// it. Escaping works rune by rune and the directory ends before a '/', so the escaped
		// directory is a prefix of the escaped path.
		out.Files[i] = reviewapi.File{
			Status: status, OldPath: oldPath, NewPath: newPath,
			OldMode: string(f.OldMode), NewMode: string(f.NewMode), Commentable: review.CommentableFile(f),
			VendoredDir: display(snap.VendoredDir(i)),
		}
		if out.Files[i].Round, err = toRoundJSON(g.prior, i); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	prior := g.prior
	out.LastReviewAt = prior.LastAt()
	out.Earlier = make([]reviewapi.EarlierComment, 0, len(prior.Earlier()))
	for _, c := range prior.Earlier() {
		j, err := toEarlierJSON(prior.EarlierAt(), c)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out.Earlier = append(out.Earlier, j)
	}
	d := s.draft()
	out.Comments, out.Viewed, out.Summary, out.HideWhitespace = d.Comments, d.Viewed, d.Summary, d.HideWhitespace
	for _, st := range s.cfg.Session.Steps() {
		out.Steps = append(out.Steps, reviewapi.Step{Title: st.Title, Note: st.Note, Files: st.Files})
	}
	for _, d := range s.cfg.Session.Diagrams() {
		out.Diagrams = append(out.Diagrams, toDiagramJSON(d))
	}
	for _, c := range s.cfg.Session.InterfaceChanges() {
		out.Interface = append(out.Interface, toInterfaceJSON(c))
	}
	out.Derives = g.reads.derived.eligible()
	out.Packages = g.reads.packages.eligible()
	s.writeJSON(w, out)
	s.facts.sessionServed()
}

func (s *Server) getDraft(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, s.draft())
}

func (s *Server) draft() reviewapi.Draft {
	// Read first, so a write in between makes a client load the draft once more instead of missing it.
	revision := s.cfg.Session.Revision()
	v := s.cfg.Session.Draft()
	out := reviewapi.Draft{
		Comments: make([]reviewapi.Comment, len(v.Comments)), Summary: v.Summary,
		Viewed: make([]int, len(v.Viewed)), HideWhitespace: v.HideWhitespace, Draft: revision,
	}
	for k, c := range v.Comments {
		out.Comments[k] = toCommentJSON(c)
	}
	for k, m := range v.Viewed {
		out.Viewed[k] = m.File
	}
	return out
}

// getFile returns file i's diff. With scope=since it is the interdiff when the file has one
// (REQ-RND-010), else the snapshot diff with the reason; ws=1 adds the whitespace-only hunks.
func (s *Server) getFile(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	i, ok := g.fileIndex(w, q.Get("i"))
	if !ok {
		return
	}
	asked, ws, ok := fileQuery(w, q.Get("scope"), q.Get("ws"))
	if !ok {
		return
	}
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	ctx := r.Context()
	d, scope, unavailable, err := g.fileDiff(ctx, i, asked)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kind, err := kindName(d.Facts.Kind)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	facts := d.Facts
	out := reviewapi.FileDiff{
		Kind: kind, Large: facts.Large,
		Old:   reviewapi.FileSide{Present: facts.Old.Present, Lines: facts.Old.Lines, Size: facts.Old.Size},
		New:   reviewapi.FileSide{Present: facts.New.Present, Lines: facts.New.Lines, Size: facts.New.Size},
		Scope: scope, SinceUnavailable: unavailable,
	}
	f := g.snap.File(i)
	var outline sync.WaitGroup
	if g.snap.VendoredDir(i) == "" && (language.Of(f.OldPath) == language.Go || language.Of(f.NewPath) == language.Go) {
		outline.Go(func() { out.Symbols = changedSymbols(ctx, f, scope, d) })
	}
	var oldSpans, newSpans [][]highlight.Span
	if facts.Kind == source.KindText && !facts.Large {
		oldSpans, newSpans, out.Highlighted = highlightSides(ctx, s.highlighter(g, i), d)
	}
	out.Hunks, out.GapAfter = buildHunks(d, oldSpans, newSpans)
	outline.Wait()
	if err = ctx.Err(); err != nil {
		s.fail(w, r, err)
		return
	}
	if ws && facts.Kind == source.KindText {
		// Whitespace hiding degrades to showing every hunk, so a failure is logged, not fatal.
		if out.WsOnly, err = g.snap.WhitespaceOnly(ctx, d); err != nil {
			s.log.Warn("whitespace-only hunks not computed", "path", g.snap.File(i).Path(), "err", err)
			out.WsOnly = nil
		}
	}
	if scope == reviewapi.ScopeAll {
		if out.SinceAdded, err = g.prior.AddedSince(ctx, i); err != nil {
			if ctx.Err() != nil {
				s.fail(w, r, err)
				return
			}
			// Per-file decorations degrade: the file is served without them (Failure behaviour).
			s.log.Warn("lines added since review not computed", "path", g.snap.File(i).Path(), "err", err)
			out.SinceAdded = nil
		}
	}
	// Place degrades per comment and fails only when the request ends.
	placed, err := g.prior.Place(ctx, i)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, pl := range placed {
		if pl.Cause != nil {
			s.log.Warn("earlier comment not placed", "id", pl.ID, "path", g.snap.File(i).Path(), "err", pl.Cause)
		}
	}
	if out.Earlier, err = placementsJSON(g.prior, placed); err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeJSON(w, out)
}

// fileQuery reads a file request's scope and ws parameters.
func fileQuery(w http.ResponseWriter, scopeParam, ws string) (scope reviewapi.FileScope, wsOnly, ok bool) {
	switch reviewapi.FileScope(scopeParam) {
	case "", reviewapi.ScopeAll:
		scope = reviewapi.ScopeAll
	case reviewapi.ScopeSince:
		scope = reviewapi.ScopeSince
	default:
		http.Error(w, `scope must be "all" or "since"`, http.StatusBadRequest)
		return "", false, false
	}
	switch ws {
	case "", "0":
	case "1":
		wsOnly = true
	default:
		http.Error(w, `ws must be "0" or "1"`, http.StatusBadRequest)
		return "", false, false
	}
	return scope, wsOnly, true
}

// fileDiff returns file i's diff to show: the interdiff when asked for reviewapi.ScopeSince and the file has
// one, else the snapshot diff, with the scope shown and why the interdiff is not.
func (g *generation) fileDiff(ctx context.Context, i int, asked reviewapi.FileScope) (d source.FileDiff, scope reviewapi.FileScope, unavailable reviewapi.SinceUnavailable, err error) {
	if asked == reviewapi.ScopeSince {
		var fb round.Fallback
		if d, fb, err = g.prior.Since(ctx, i); err != nil {
			return source.FileDiff{}, "", "", err
		}
		if fb == round.NoFallback {
			return d, reviewapi.ScopeSince, "", nil
		}
		if unavailable, err = fallbackName(fb); err != nil {
			return source.FileDiff{}, "", "", err
		}
	}
	d, err = g.snap.Diff(ctx, i)
	return d, reviewapi.ScopeAll, unavailable, err
}

// highlighter tokenizes file i's text. Its language is decided once, from the file's shown path,
// for both sides and for context lines.
type highlighter struct {
	s    *Server
	path string
	lang language.ID
}

func (s *Server) highlighter(g *generation, i int) highlighter {
	f := g.snap.File(i)
	return highlighter{s: s, path: f.Path(), lang: language.Of(f.Path())}
}

func (h highlighter) enabled() bool { return highlight.Supports(h.lang) }

// lines tokenizes one side within highlightBudget, logging a failure. Only the lines keep accepts
// get spans.
func (h highlighter) lines(ctx context.Context, data []byte, keep func(line int) bool) ([][]highlight.Span, error) {
	ctx, cancel := context.WithTimeout(ctx, highlightBudget)
	defer cancel()
	spans, err := highlight.Lines(ctx, h.lang, validText(data), keep)
	if err != nil {
		h.s.log.Warn("highlight failed", "path", h.path, "err", err)
	}
	return spans, err
}

// highlightSides tokenizes each present side's whole content, each within highlightBudget.
// Highlighting is all or nothing per file, so a failure on either side drops both.
func highlightSides(ctx context.Context, h highlighter, d source.FileDiff) (oldSpans, newSpans [][]highlight.Span, ok bool) {
	if !h.enabled() {
		return nil, nil, false
	}
	var err error
	if d.Old != nil {
		if oldSpans, err = h.lines(ctx, d.Old, hunkLines(d.Hunks, source.SideOld)); err != nil {
			return nil, nil, false
		}
	}
	if d.New != nil {
		if newSpans, err = h.lines(ctx, d.New, hunkLines(d.Hunks, source.SideNew)); err != nil {
			return nil, nil, false
		}
	}
	return oldSpans, newSpans, true
}

// hunkLines returns a keep function for highlight.Lines accepting the lines inside the hunks on
// side. It relies on Lines asking in increasing line order and on
// hunks being in file order, so each call costs amortised constant time.
func hunkLines(hunks []source.Hunk, side source.Side) func(line int) bool {
	k := 0
	return func(n int) bool {
		for ; k < len(hunks); k++ {
			start, count := hunks[k].NewStart, hunks[k].NewCount
			if side == source.SideOld {
				start, count = hunks[k].OldStart, hunks[k].OldCount
			}
			if n < start+count {
				return n >= start
			}
		}
		return false
	}
}

// getContext returns the unchanged lines from..to, numbered by the new side, for context expansion.
// The range must lie inside one gap; source.FileFacts.Gaps decides which files have any.
func (s *Server) getContext(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	i, ok := g.fileIndex(w, q.Get("i"))
	if !ok {
		return
	}
	asked, _, ok := fileQuery(w, q.Get("scope"), "")
	if !ok {
		return
	}
	from, errFrom := strconv.Atoi(q.Get("from"))
	to, errTo := strconv.Atoi(q.Get("to"))
	if errFrom != nil || errTo != nil || from < 1 || to < from {
		http.Error(w, "from and to must be line numbers with from <= to", http.StatusBadRequest)
		return
	}
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	d, scope, _, err := g.fileDiff(r.Context(), i, asked)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if asked == reviewapi.ScopeSince && scope != reviewapi.ScopeSince {
		// The interdiff the page expanded is gone, as when its blob was pruned since.
		http.Error(w, "the file has no interdiff", http.StatusConflict)
		return
	}
	lines, err := d.Context(from, to)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := reviewapi.ContextLines{Lines: make([]reviewapi.Line, 0, len(lines))}
	var spans [][]highlight.Span
	if h := s.highlighter(g, i); h.enabled() {
		spans, err = h.lines(r.Context(), d.New, func(n int) bool { return n >= from && n <= to })
		out.Highlighted = err == nil
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, reviewapi.Line{
			Old: l.Old, New: l.New, Text: strings.ToValidUTF8(l.Text, "\uFFFD"), Spans: spansAt(spans, l.New),
		})
	}
	s.writeJSON(w, out)
}

// putComment creates or edits a comment; the precondition says which. If-None-Match: * creates and
// never overwrites. If-Match: "<version>" edits the body of the comment at that version, so an edit
// never resurrects a deleted comment nor overwrites another writer's text. The server sends no ETag:
// comments arrive in bulk, so the JSON version is the entity tag.
func (s *Server) putComment(w http.ResponseWriter, r *http.Request) {
	create := r.Header.Get("If-None-Match")
	match := r.Header.Get("If-Match")
	switch {
	case create == "" && match == "":
		http.Error(w, `send If-None-Match: * to create or If-Match: "<version>" to edit`, http.StatusPreconditionRequired)
	case create != "" && match != "":
		http.Error(w, "send one of If-None-Match and If-Match, not both", http.StatusBadRequest)
	case create != "":
		s.createComment(w, r, create)
	default:
		s.editComment(w, r, match)
	}
}

func (s *Server) createComment(w http.ResponseWriter, r *http.Request, ifNoneMatch string) {
	if ifNoneMatch != "*" {
		http.Error(w, "a create sends If-None-Match: *", http.StatusBadRequest)
		return
	}
	var req reviewapi.CreateComment
	if !readJSON(w, r, &req) {
		return
	}
	if req.Target == nil {
		http.Error(w, "a create needs a target", http.StatusBadRequest)
		return
	}
	p, err := toPlacement(*req.Target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if k := p.Kind(); k == review.TargetLine || k == review.TargetRange {
		// Validating a line reads the file's diff, so it shares the file-view bound.
		if err = s.acquire(r.Context()); err != nil {
			s.fail(w, r, err)
			return
		}
		defer s.release()
	}
	c, err := s.cfg.Session.CreateComment(r.Context(), r.PathValue("id"), p, req.Body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeJSON(w, toCommentJSON(c))
}

func (s *Server) editComment(w http.ResponseWriter, r *http.Request, ifMatch string) {
	version, ok := parseVersion(ifMatch)
	if !ok {
		http.Error(w, `an edit sends If-Match: "<version>", the comment's version in quotes`, http.StatusBadRequest)
		return
	}
	var req reviewapi.EditComment
	if !readJSON(w, r, &req) {
		return
	}
	c, err := s.cfg.Session.EditComment(r.PathValue("id"), version, req.Body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeJSON(w, toCommentJSON(c))
}

// parseVersion reads an If-Match entity tag: one comment version as a quoted decimal.
func parseVersion(tag string) (int64, bool) {
	digits, ok := strings.CutPrefix(tag, `"`)
	if !ok {
		return 0, false
	}
	if digits, ok = strings.CutSuffix(digits, `"`); !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	v, err := strconv.ParseInt(digits, 10, 64)
	return v, err == nil
}

// toPlacement converts j, or says why its shape is wrong: an unknown kind, or not exactly the members
// that kind takes. Members a kind does not take are rejected, not ignored. Whether the placement fits
// the snapshot is review's (422).
func toPlacement(j reviewapi.Placement) (review.Placement, error) {
	file := j.File != nil
	lines := j.Line != nil || j.Start != nil || j.End != nil
	switch review.TargetKind(j.Kind) {
	case review.TargetReview:
		if file || j.Side != "" || lines {
			return review.Placement{}, errors.New("a review comment takes no file, side or lines")
		}
		return review.OnReview(), nil
	case review.TargetFile:
		if !file || j.Side != "" || lines {
			return review.Placement{}, errors.New("a file comment takes a file and no side or lines")
		}
		return review.OnFile(*j.File), nil
	case review.TargetLine:
		if !file || j.Line == nil || j.Start != nil || j.End != nil {
			return review.Placement{}, errors.New("a line comment takes a file, a side and a line")
		}
		return review.OnLine(*j.File, review.Side(j.Side), *j.Line), nil
	case review.TargetRange:
		if !file || j.Start == nil || j.End == nil || j.Line != nil {
			return review.Placement{}, errors.New("a range comment takes a file, a side, a start and an end")
		}
		return review.OnRange(*j.File, review.Side(j.Side), *j.Start, *j.End), nil
	default:
		return review.Placement{}, fmt.Errorf("unknown target %q", j.Kind)
	}
}

// deleteComment deletes the comment at the If-Match version, so a page that has not seen a newer
// edit cannot discard it (412). An absent comment is already deleted (204).
func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request) {
	match := r.Header.Get("If-Match")
	if match == "" {
		http.Error(w, `send If-Match: "<version>" to delete`, http.StatusPreconditionRequired)
		return
	}
	version, ok := parseVersion(match)
	if !ok {
		http.Error(w, `a delete sends If-Match: "<version>", the comment's version in quotes`, http.StatusBadRequest)
		return
	}
	if err := s.cfg.Session.DeleteComment(r.PathValue("id"), version); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteComments deletes the listed comments at the versions the page showed, all or none
// (REQ-CMT-013).
func (s *Server) deleteComments(w http.ResponseWriter, r *http.Request) {
	var req reviewapi.DeleteComments
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.Comments) == 0 || len(req.Comments) > review.MaxComments {
		http.Error(w, fmt.Sprintf("give 1 to %d comments", review.MaxComments), http.StatusBadRequest)
		return
	}
	at := make(map[string]int64, len(req.Comments))
	for _, c := range req.Comments {
		if _, dup := at[c.ID]; dup {
			http.Error(w, fmt.Sprintf("comment %q is listed twice", c.ID), http.StatusBadRequest)
			return
		}
		at[c.ID] = c.Version
	}
	if err := s.cfg.Session.DeleteComments(at); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) putSummary(w http.ResponseWriter, r *http.Request) {
	var req reviewapi.SetSummary
	if !readJSON(w, r, &req) {
		return
	}
	if err := s.cfg.Session.SetSummary(req.Summary); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// maxQuoteIDs bounds one quotes request. The Finish dialog and the Interface changes view ask for
// the rows they have mounted, at most their visible rows plus overscan.
const maxQuoteIDs = 128

// getQuotes returns the code the result quotes for each requested line or range comment, so the
// Finish dialog shows what the agent will receive. Comments that do not exist or quote nothing are
// left out.
func (s *Server) getQuotes(w http.ResponseWriter, r *http.Request) {
	ids := r.URL.Query()["id"]
	if len(ids) == 0 || len(ids) > maxQuoteIDs {
		http.Error(w, fmt.Sprintf("give 1 to %d id parameters", maxQuoteIDs), http.StatusBadRequest)
		return
	}
	// Quoting reads blobs, so it shares the file-view bound.
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	quotes, err := s.cfg.Session.Quotes(r.Context(), ids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make(map[string]reviewapi.Quote, len(quotes))
	for id, q := range quotes {
		out[id] = *toQuoteJSON(&q)
	}
	s.writeJSON(w, out)
}

// getInterfaceQuotes returns, for each i parameter, the quoted lines of interface change i's
// ranges, in request order (REQ-NAV-017).
func (s *Server) getInterfaceQuotes(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()["i"]
	if len(params) == 0 || len(params) > maxQuoteIDs {
		http.Error(w, fmt.Sprintf("give 1 to %d i parameters", maxQuoteIDs), http.StatusBadRequest)
		return
	}
	n := len(s.cfg.Session.InterfaceChanges())
	indexes := make([]int, len(params))
	for k, p := range params {
		i, err := strconv.Atoi(p)
		if err != nil || i < 0 || i >= n {
			http.Error(w, fmt.Sprintf("i %q is not an interface change index", p), http.StatusBadRequest)
			return
		}
		indexes[k] = i
	}
	// Quoting reads blobs, so it shares the file-view bound.
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	quotes, err := s.cfg.Session.InterfaceQuotes(r.Context(), indexes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeJSON(w, toInterfaceQuotesJSON(quotes))
}

func toInterfaceQuotesJSON(quotes []review.InterfaceQuote) []reviewapi.InterfaceQuote {
	out := make([]reviewapi.InterfaceQuote, len(quotes))
	for k, q := range quotes {
		out[k] = reviewapi.InterfaceQuote{
			Old: toQuoteJSON(q.Old), New: toQuoteJSON(q.New), OldCause: toQuoteJSON(q.OldCause), NewCause: toQuoteJSON(q.NewCause),
		}
	}
	return out
}

func toQuoteJSON(q *review.Quote) *reviewapi.Quote {
	if q == nil {
		return nil
	}
	code := make([]string, len(q.Code))
	for k, l := range q.Code {
		code[k] = strings.ToValidUTF8(l, "\uFFFD")
	}
	return &reviewapi.Quote{Code: code, Note: q.Note()}
}

// getResult returns the Markdown result of the current draft for Copy.
func (s *Server) getResult(w http.ResponseWriter, r *http.Request) {
	// Rendering quotes every line and range comment, so it shares the file-view bound.
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	res, err := s.cfg.Session.Result(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	if _, err := w.Write(review.RenderMarkdown(res)); err != nil {
		s.log.Warn("write response", "path", r.URL.Path, "err", err)
	}
}

// postFinish delivers the result and only then replies. A finish that reaches delivery ends the
// session whether or not delivery succeeded; Run stops serving after this response.
func (s *Server) postFinish(w http.ResponseWriter, r *http.Request) {
	// Delivery must not depend on the browser staying connected.
	d, err := s.cfg.Session.Finish(context.WithoutCancel(r.Context()), s.cfg.Deliver)
	if deliveryErr, ok := errors.AsType[*review.DeliveryError](err); ok {
		s.log.Error("review result not delivered", "err", deliveryErr)
		s.writeJSON(w, reviewapi.Delivery{Error: "the review result was not delivered: " + deliveryErr.Err.Error()})
		s.end(DeliveryFailed)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if d.DraftErr != nil {
		// The result was delivered; the draft expires later.
		s.log.Warn("delete draft after delivery", "err", d.DraftErr)
	}
	s.writeJSON(w, reviewapi.Delivery{Delivered: true, Markdown: string(review.RenderMarkdown(d.Result))})
	s.end(Finished)
}

func (s *Server) postCancel(w http.ResponseWriter, r *http.Request) {
	err := s.cfg.Session.Cancel()
	if errors.Is(err, review.ErrEnded) {
		s.fail(w, r, err)
		return
	}
	if err != nil {
		// The session has ended; a draft that could not be deleted expires later.
		s.log.Warn("delete draft after cancel", "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
	s.end(Cancelled)
}

// postPageClosed records a page's close notice. It always replies 204, also after the session has
// ended: the page is going away and reads no reply.
func (s *Server) postPageClosed(w http.ResponseWriter, r *http.Request) {
	s.presence.close(requestPage(r))
	w.WriteHeader(http.StatusNoContent)
}

// getPresence replies with headers alone and holds the connection until the client goes or the session
// ends, which ends the reply cleanly. A client that cannot promise a close notice, because it may be
// killed, is noticed by its connection instead.
func (s *Server) getPresence(w http.ResponseWriter, r *http.Request) {
	defer s.presence.hold(requestPage(r))()
	w.WriteHeader(http.StatusOK)
	if err := http.NewResponseController(w).Flush(); err != nil {
		return // the client has gone
	}
	<-r.Context().Done()
}

// getStatus reports the current generation's line counts found since index `since` and whether
// the change under review has changed. With check=1, from a visible page, it may run the change
// check first (REQ-SES-014). It is not bound to a generation: the reply names the current one,
// and its facts are that generation's.
func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since := 0
	if v := q.Get("since"); v != "" {
		var err error
		if since, err = strconv.Atoi(v); err != nil {
			http.Error(w, "since must be an integer", http.StatusBadRequest)
			return
		}
	}
	wsKnown, ok := flag(w, q, "ws_known")
	if !ok {
		return
	}
	check, ok := flag(w, q, "check")
	if !ok {
		return
	}
	g := s.gen.Load()
	if check {
		s.checkChanged(r.Context(), g)
	}
	marks := wsMarksWanted
	if wsKnown {
		marks = wsMarksHeld
	}
	v := g.reads.facts.since(since, marks)
	out := reviewapi.Status{
		Generation: g.id, Changed: g.changed.Load(), Counts: make([]reviewapi.FileCount, len(v.counts)),
		Next: v.next, CountsDone: v.countDone, CountsError: v.countErr,
		Generated: v.generated, GeneratedDone: v.genDone, GeneratedError: v.genErr,
		Whitespace: v.ws, WhitespaceDone: v.wsDone, WhitespaceError: v.wsErr,
		Derivation:  reviewapi.DerivationState(g.reads.derived.report.Load().State),
		Packages:    g.reads.packages.state(),
		Arrangement: s.arranged.Load(), Draft: s.cfg.Session.Revision(),
	}
	for k, fc := range v.counts {
		out.Counts[k] = reviewapi.FileCount{I: fc.i, Added: fc.c.Added, Deleted: fc.c.Deleted, Binary: fc.c.Binary}
	}
	s.writeJSON(w, out)
}

// flag reads query parameter name as "0" or "1"; absent is false.
func flag(w http.ResponseWriter, q url.Values, name string) (set, ok bool) {
	switch q.Get(name) {
	case "", "0":
		return false, true
	case "1":
		return true, true
	default:
		http.Error(w, name+` must be "0" or "1"`, http.StatusBadRequest)
		return false, false
	}
}

func (g *generation) fileIndex(w http.ResponseWriter, v string) (int, bool) {
	i, err := strconv.Atoi(v)
	if err != nil || i < 0 || i >= g.snap.FileCount() {
		http.Error(w, "unknown file index", http.StatusNotFound)
		return 0, false
	}
	return i, true
}

// fail maps a domain error to a status. Unexpected errors are logged in full and reported as
// internal errors.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *review.InvalidError
	switch {
	case errors.As(err, &invalid):
		http.Error(w, invalid.Reason, http.StatusUnprocessableEntity)
	case errors.Is(err, review.ErrEnded):
		http.Error(w, err.Error(), http.StatusGone)
	case errors.Is(err, review.ErrRefreshed):
		stale(w, s.gen.Load().id)
	case errors.Is(err, review.ErrBusy):
		http.Error(w, err.Error(), http.StatusConflict)
	case isLocked(err):
		// A refresh to a snapshot another rvw session is reviewing.
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, review.ErrCommentExists), errors.Is(err, review.ErrNoComment), errors.Is(err, review.ErrStale):
		http.Error(w, err.Error(), http.StatusPreconditionFailed)
	case errors.Is(err, source.ErrNoContext):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, source.ErrOutsideGap):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case r.Context().Err() != nil:
		// The client went away, or the session ended and the server is stopping.
		http.Error(w, "the request was cancelled", http.StatusServiceUnavailable)
	default:
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func isLocked(err error) bool {
	_, ok := errors.AsType[*review.LockedError](err)
	return ok
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.UnmarshalRead(r.Body, v, json.RejectUnknownMembers(true)); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

// writeJSON replies 200 with v. Repository content may hold invalid UTF-8; JSON carries it as
// U+FFFD.
func (s *Server) writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.MarshalWrite(w, v, jsontext.AllowInvalidUTF8(true)); err != nil {
		// The status is sent; the client sees a truncated body that fails to parse.
		s.log.Warn("encode response", "err", err)
	}
}

func toDiagramJSON(d review.Diagram) reviewapi.Diagram {
	out := reviewapi.Diagram{Title: d.Title, Note: d.Note, Nodes: make([]reviewapi.Node, len(d.Nodes)), Edges: make([]reviewapi.Edge, len(d.Edges))}
	for k, n := range d.Nodes {
		files := n.Files
		if files == nil {
			files = []int{}
		}
		out.Nodes[k] = reviewapi.Node{ID: n.ID, Label: n.Label, Note: n.Note, Change: string(n.Change), Files: files}
	}
	for k, e := range d.Edges {
		out.Edges[k] = reviewapi.Edge{Label: e.Label, Change: string(e.Change), From: e.From, To: e.To}
	}
	return out
}

func toInterfaceJSON(c iface.Entry) reviewapi.InterfaceChange {
	return reviewapi.InterfaceChange{
		Name: c.Name, Status: reviewapi.InterfaceStatus(c.Status()), Impact: reviewapi.Impact(c.Impact), Note: c.Note,
		Old: toInterfaceRangeJSON(c.Old), New: toInterfaceRangeJSON(c.New),
	}
}

func toInterfaceRangeJSON(r *iface.Range) *reviewapi.InterfaceRange {
	if r == nil {
		return nil
	}
	out := &reviewapi.InterfaceRange{Path: r.Path, Start: r.Lines.Start, End: r.Lines.End}
	if r.Marks != nil {
		out.File, out.Changed = &r.Marks.File, r.Marks.Changed
	}
	return out
}
