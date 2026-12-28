package server

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/worddiff"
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

// getSession returns the session document for the current generation, which the request does not name.
func (s *Server) getSession(context.Context, h.Request[h.Empty]) (h.Response[reviewapi.Session], error) {
	out, err := s.session(s.gen.Load())
	return h.OK(out), err
}

func (s *Server) session(g *generation) (reviewapi.Session, error) {
	snap := g.snap
	renames, err := renameDetectionName(snap.RenameDetection())
	if err != nil {
		return reviewapi.Session{}, err
	}
	out := reviewapi.Session{
		Source: snap.Source().String(), RenameDetection: renames,
		Files:            make([]reviewapi.File, snap.FileCount()),
		Search:           reviewapi.SearchLimits{MinChars: source.MinSearchTextRunes, MaxBytes: source.MaxSearchTextBytes},
		StatusIntervalMs: statusInterval.Milliseconds(),
		Generation:       g.id, Moved: toMovedJSON(g.moved),
	}
	for i := range out.Files {
		f := snap.File(i)
		status, err := statusName(f.Status)
		if err != nil {
			return reviewapi.Session{}, err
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
		out.Files[i].Round = toRoundJSON(g.prior, i)
	}
	prior := g.prior
	out.LastReviewAt = prior.LastAt()
	out.Earlier = make([]reviewapi.EarlierComment, 0, len(prior.Earlier()))
	for _, c := range prior.Earlier() {
		j, err := toEarlierJSON(prior.EarlierAt(), c)
		if err != nil {
			return reviewapi.Session{}, err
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
	return out, nil
}

func (s *Server) getDraft(context.Context, *generation, h.Request[h.Empty]) (reviewapi.Draft, error) {
	return s.draft(), nil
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
func (s *Server) getFile(ctx context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.FileDiff, error) {
	var i int
	var asked reviewapi.FileScope
	var ws bool
	if err := r.Parse(func(p *h.Params) {
		i, asked = p.Query("i", g.fileIndex), scopeParam(p)
		ws = p.QueryOr("ws", false, flag)
	}); err != nil {
		return reviewapi.FileDiff{}, err
	}
	if err := s.takeSlot(ctx); err != nil {
		return reviewapi.FileDiff{}, err
	}
	d, scope, unavailable, err := g.fileDiff(ctx, i, asked)
	if err != nil {
		return reviewapi.FileDiff{}, err
	}
	kind, err := kindName(d.Facts.Kind)
	if err != nil {
		return reviewapi.FileDiff{}, err
	}
	facts := d.Facts
	out := reviewapi.FileDiff{
		Kind: kind, Large: facts.Large,
		Old:   reviewapi.FileSide{Present: facts.Old.Present, Lines: facts.Old.Lines, Size: facts.Old.Size},
		New:   reviewapi.FileSide{Present: facts.New.Present, Lines: facts.New.Lines, Size: facts.New.Size},
		Scope: scope, SinceUnavailable: unavailable,
	}
	var oldSpans, newSpans [][]highlight.Span
	if facts.Kind == source.KindText && !facts.Large {
		oldSpans, newSpans, out.Highlighted = highlightSides(ctx, s.highlighter(g, i), d)
	}
	out.Hunks, out.GapAfter = buildHunks(d, oldSpans, newSpans)
	if err = ctx.Err(); err != nil {
		return reviewapi.FileDiff{}, err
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
				return reviewapi.FileDiff{}, err
			}
			// Per-file decorations degrade: the file is served without them (Failure behaviour).
			s.log.Warn("lines added since review not computed", "path", g.snap.File(i).Path(), "err", err)
			out.SinceAdded = nil
		}
	}
	// Place degrades per comment and fails only when the request ends.
	placed, err := g.prior.Place(ctx, i)
	if err != nil {
		return reviewapi.FileDiff{}, err
	}
	for _, pl := range placed {
		if pl.Cause != nil {
			s.log.Warn("earlier comment not placed", "id", pl.ID, "path", g.snap.File(i).Path(), "err", pl.Cause)
		}
	}
	if out.Earlier, err = placementsJSON(g.prior, placed); err != nil {
		return reviewapi.FileDiff{}, err
	}
	return out, nil
}

func scopeParam(p *h.Params) reviewapi.FileScope {
	return p.QueryOr("scope", reviewapi.ScopeAll, h.OneOf(reviewapi.ScopeAll, reviewapi.ScopeSince))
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

// lines tokenizes one side within highlight.Budget, logging a failure. Only the lines keep accepts
// get spans.
func (h highlighter) lines(ctx context.Context, data []byte, keep func(line int) bool) ([][]highlight.Span, error) {
	ctx, cancel := context.WithTimeout(ctx, highlight.Budget)
	defer cancel()
	spans, err := highlight.Lines(ctx, h.lang, validText(data), keep)
	if err != nil {
		h.s.log.Warn("highlight failed", "path", h.path, "err", err)
	}
	return spans, err
}

// highlightSides tokenizes each present side's whole content, each within highlight.Budget.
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
func (s *Server) getContext(ctx context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.ContextLines, error) {
	var i, from, to int
	var asked reviewapi.FileScope
	if err := r.Parse(func(p *h.Params) {
		i, asked = p.Query("i", g.fileIndex), scopeParam(p)
		from, to = p.Query("from", lineNumber), p.Query("to", lineNumber)
	}); err != nil {
		return reviewapi.ContextLines{}, err
	}
	if to < from {
		return reviewapi.ContextLines{}, refuse(http.StatusBadRequest, "to is before from")
	}
	if err := s.takeSlot(ctx); err != nil {
		return reviewapi.ContextLines{}, err
	}
	d, scope, _, err := g.fileDiff(ctx, i, asked)
	if err != nil {
		return reviewapi.ContextLines{}, err
	}
	if asked == reviewapi.ScopeSince && scope != reviewapi.ScopeSince {
		// The interdiff the client expanded is gone, as when its blob was pruned since.
		return reviewapi.ContextLines{}, refuse(http.StatusConflict, "the file has no interdiff")
	}
	lines, err := d.Context(from, to)
	if err != nil {
		return reviewapi.ContextLines{}, err
	}
	out := reviewapi.ContextLines{Lines: make([]reviewapi.Line, 0, len(lines))}
	var spans [][]highlight.Span
	if hl := s.highlighter(g, i); hl.enabled() {
		spans, err = hl.lines(ctx, d.New, func(n int) bool { return n >= from && n <= to })
		out.Highlighted = err == nil
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, reviewapi.Line{
			Old: l.Old, New: l.New, Text: strings.ToValidUTF8(l.Text, "\uFFFD"), Spans: spansAt(spans, l.New),
		})
	}
	return out, nil
}

// putComment creates or edits a comment; the precondition says which. If-None-Match: * creates and
// never overwrites. If-Match: "<version>" edits the body of the comment at that version, so an edit
// never resurrects a deleted comment nor overwrites another writer's text. The server sends no ETag:
// comments arrive in bulk, so the JSON version is the entity tag.
func (s *Server) putComment(ctx context.Context, _ *generation, r h.Request[h.RawBody]) (reviewapi.Comment, error) {
	create, match := r.HTTP().Header.Get("If-None-Match"), r.HTTP().Header.Get("If-Match")
	var c review.Comment
	var err error
	switch {
	case create == "" && match == "":
		err = refuse(http.StatusPreconditionRequired, `send If-None-Match: * to create or If-Match: "<version>" to edit`)
	case create != "" && match != "":
		err = refuse(http.StatusBadRequest, "send one of If-None-Match and If-Match, not both")
	case create == "*":
		c, err = s.createComment(ctx, r)
	case create != "":
		err = refuse(http.StatusBadRequest, "a create sends If-None-Match: *")
	default:
		c, err = s.editComment(r, match)
	}
	if err != nil {
		return reviewapi.Comment{}, err
	}
	return toCommentJSON(c), nil
}

// commentBody decodes the body of r, whose shape depends on the precondition.
func commentBody[T any](r h.Request[h.RawBody]) (T, error) {
	var body T
	if err := json.UnmarshalRead(r.Body().Reader(), &body, json.RejectUnknownMembers(true)); err != nil {
		return body, errors.Join(err, refuse(http.StatusBadRequest, "invalid JSON: "+err.Error()))
	}
	return body, nil
}

func (s *Server) createComment(ctx context.Context, r h.Request[h.RawBody]) (review.Comment, error) {
	req, err := commentBody[reviewapi.CreateComment](r)
	if err != nil {
		return review.Comment{}, err
	}
	if req.Target == nil {
		return review.Comment{}, refuse(http.StatusBadRequest, "a create needs a target")
	}
	p, err := toPlacement(*req.Target)
	if err != nil {
		return review.Comment{}, refuse(http.StatusBadRequest, err.Error())
	}
	if k := p.Kind(); k == review.TargetLine || k == review.TargetRange {
		// Validating a line reads the file's diff, so it shares the file-view bound.
		if err = s.takeSlot(ctx); err != nil {
			return review.Comment{}, err
		}
	}
	return s.cfg.Session.CreateComment(ctx, r.HTTP().PathValue("id"), p, req.Body)
}

func (s *Server) editComment(r h.Request[h.RawBody], ifMatch string) (review.Comment, error) {
	version, ok := parseVersion(ifMatch)
	if !ok {
		return review.Comment{}, refuse(http.StatusBadRequest, `an edit sends If-Match: "<version>", the comment's version in quotes`)
	}
	req, err := commentBody[reviewapi.EditComment](r)
	if err != nil {
		return review.Comment{}, err
	}
	return s.cfg.Session.EditComment(r.HTTP().PathValue("id"), version, req.Body)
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

// deleteComment deletes the comment at the If-Match version, so a client that has not seen a newer
// edit cannot discard it (412). An absent comment is already deleted (204).
func (s *Server) deleteComment(_ context.Context, _ *generation, r h.Request[h.Empty]) (h.Empty, error) {
	match := r.HTTP().Header.Get("If-Match")
	if match == "" {
		return h.Empty{}, refuse(http.StatusPreconditionRequired, `send If-Match: "<version>" to delete`)
	}
	version, ok := parseVersion(match)
	if !ok {
		return h.Empty{}, refuse(http.StatusBadRequest, `a delete sends If-Match: "<version>", the comment's version in quotes`)
	}
	return h.Empty{}, s.cfg.Session.DeleteComment(r.HTTP().PathValue("id"), version)
}

// deleteComments deletes the listed comments at the versions the client showed, all or none
// (REQ-CMT-013).
func (s *Server) deleteComments(_ context.Context, _ *generation, r h.Request[reviewapi.DeleteComments]) (h.Empty, error) {
	comments := r.Body().Comments
	if len(comments) == 0 || len(comments) > review.MaxComments {
		return h.Empty{}, refuse(http.StatusBadRequest, fmt.Sprintf("give 1 to %d comments", review.MaxComments))
	}
	at := make(map[string]int64, len(comments))
	for _, c := range comments {
		if _, dup := at[c.ID]; dup {
			return h.Empty{}, refuse(http.StatusBadRequest, fmt.Sprintf("comment %q is listed twice", c.ID))
		}
		at[c.ID] = c.Version
	}
	return h.Empty{}, s.cfg.Session.DeleteComments(at)
}

func (s *Server) putSummary(_ context.Context, _ *generation, r h.Request[reviewapi.SetSummary]) (h.Empty, error) {
	return h.Empty{}, s.cfg.Session.SetSummary(r.Body().Summary)
}

// maxQuoteIDs bounds one quotes request.
const maxQuoteIDs = 128

// quoteIndexes reads the name parameters of a quotes request: 1 to maxQuoteIDs indexes below n, each of kind.
func quoteIndexes(r h.Request[h.Empty], name, kind string, n int) ([]int, error) {
	wrongCount := refuse(http.StatusBadRequest, fmt.Sprintf("give 1 to %d %s parameters", maxQuoteIDs, name))
	if len(r.HTTP().URL.Query()[name]) > maxQuoteIDs {
		return nil, wrongCount
	}
	var indexes []int
	if err := r.Parse(func(p *h.Params) {
		indexes = p.QueryAll(name, func(v string) (int, error) {
			i, err := strconv.Atoi(v)
			if err != nil || i < 0 || i >= n {
				return 0, fmt.Errorf("%q is not %s index", v, kind)
			}
			return i, nil
		})
	}); err != nil {
		return nil, err
	}
	if len(indexes) == 0 {
		return nil, wrongCount
	}
	return indexes, nil
}

// getInterfaceQuotes returns, for each i parameter, the quoted lines of interface change i's
// ranges, in request order (REQ-NAV-017).
func (s *Server) getInterfaceQuotes(ctx context.Context, _ *generation, r h.Request[h.Empty]) ([]reviewapi.InterfaceQuote, error) {
	indexes, err := quoteIndexes(r, "i", "an interface change", len(s.cfg.Session.InterfaceChanges()))
	if err != nil {
		return nil, err
	}
	if err = s.takeSlot(ctx); err != nil {
		return nil, err
	}
	quotes, err := s.cfg.Session.InterfaceQuotes(ctx, indexes)
	if err != nil {
		return nil, err
	}
	return toInterfaceQuotesJSON(quotes), nil
}

func toInterfaceQuotesJSON(quotes []review.InterfaceQuote) []reviewapi.InterfaceQuote {
	out := make([]reviewapi.InterfaceQuote, len(quotes))
	for k, q := range quotes {
		j := &out[k]
		j.Old, j.New, j.Rows = quoteRows(q.Old, q.New)
		j.OldCause, j.NewCause, j.CauseRows = quoteRows(q.OldCause, q.NewCause)
	}
	return out
}

type quoteSide struct {
	quote             *reviewapi.Quote
	changed           []bool
	start, at, offset int
}

func toQuoteSide(q *review.QuotedRange) quoteSide {
	if q == nil {
		return quoteSide{}
	}
	code := make([]string, len(q.Code))
	for k, l := range q.Code {
		code[k] = strings.ToValidUTF8(l, "\uFFFD")
	}
	return quoteSide{
		quote: &reviewapi.Quote{Code: code, Note: q.Note()}, changed: q.Marks.Changed[:len(code)],
		start: q.Lines.Start, at: q.Marks.ContextBefore, offset: q.Marks.RunOffset,
	}
}

// Within a file the unchanged lines have the same ordinal on both sides.
// At each ordinal show the removals and additions before the shared context line.
func quoteRows(before, after *review.QuotedRange) (*reviewapi.Quote, *reviewapi.Quote, []reviewapi.QuoteRow) {
	a, b := toQuoteSide(before), toQuoteSide(after)
	same := before != nil && after != nil && before.Marks.File == after.Marks.File
	n, m := len(a.changed), len(b.changed)
	var rows []reviewapi.QuoteRow
	for i, j := 0, 0; i < n || j < m; {
		left := i < n && (j == m || !same || a.at <= b.at)
		right := j < m && (i == n || same && b.at <= a.at)
		first, removed := i, len(rows)
		for left && i < n && a.changed[i] {
			rows = append(rows, reviewapi.QuoteRow{Old: a.start + i, Changed: true})
			i++
		}
		for k := 0; right && j < m && b.changed[j]; k++ {
			row := reviewapi.QuoteRow{New: b.start + j, Changed: true}
			if pair := k + b.offset - a.offset; pair >= 0 && first+pair < i {
				rows[removed+pair].Words, row.Words, _ = worddiff.Diff(a.quote.Code[first+pair], b.quote.Code[j])
			}
			rows = append(rows, row)
			j++
		}
		var context reviewapi.QuoteRow
		if left && i < n {
			context.Old = a.start + i
			i++
			a.at++
			a.offset = 0
		}
		if right && j < m {
			context.New = b.start + j
			j++
			b.at++
			b.offset = 0
		}
		if context.Old != 0 || context.New != 0 {
			rows = append(rows, context)
		}
	}
	return a.quote, b.quote, rows
}

// getResult returns the Markdown result of the current draft for Copy.
func (s *Server) getResult(ctx context.Context, _ *generation, _ h.Request[h.Empty]) (h.Stream, error) {
	if err := s.takeSlot(ctx); err != nil {
		return h.Stream{}, err
	}
	res, err := s.cfg.Session.Result(ctx)
	if err != nil {
		return h.Stream{}, err
	}
	return h.NewStream("text/markdown; charset=utf-8", func(w *h.StreamWriter) error {
		_, err := w.Write(review.RenderMarkdown(res))
		return err
	}), nil
}

// postFinish delivers the result and only then replies. A finish that reaches delivery ends the
// session whether or not delivery succeeded, once this reply is written.
func (s *Server) postFinish(ctx context.Context, _ *generation, _ h.Request[h.Empty]) (reviewapi.Delivery, error) {
	// Delivery must not depend on the client staying connected.
	d, err := s.cfg.Session.Finish(context.WithoutCancel(ctx), s.cfg.Deliver)
	if deliveryErr, ok := errors.AsType[*review.DeliveryError](err); ok {
		s.log.Error("review result not delivered", "err", deliveryErr)
		decide(ctx, DeliveryFailed)
		return reviewapi.Delivery{Error: "the review result was not delivered: " + deliveryErr.Err.Error()}, nil
	}
	if err != nil {
		return reviewapi.Delivery{}, err
	}
	if d.DraftErr != nil {
		// The result was delivered; the draft expires later.
		s.log.Warn("delete draft after delivery", "err", d.DraftErr)
	}
	decide(ctx, Finished)
	return reviewapi.Delivery{Delivered: true, Markdown: string(review.RenderMarkdown(d.Result))}, nil
}

func (s *Server) postCancel(ctx context.Context, _ h.Request[h.Empty]) (h.Response[h.Empty], error) {
	err := s.cfg.Session.Cancel()
	if errors.Is(err, review.ErrEnded) {
		return h.Response[h.Empty]{}, err
	}
	if err != nil {
		// The session has ended; a draft that could not be deleted expires later.
		s.log.Warn("delete draft after cancel", "err", err)
	}
	decide(ctx, Cancelled)
	return h.NoContent[h.Empty](), nil
}

// getPresence replies with headers alone and holds the connection until the client goes or the session
// ends, which ends the reply cleanly. A client may be killed, so only the lost connection tells
// that it has gone.
func (s *Server) getPresence(w http.ResponseWriter, r *http.Request) error {
	defer s.presence.hold()()
	w.WriteHeader(http.StatusOK)
	if err := http.NewResponseController(w).Flush(); err != nil {
		return nil // the client has gone
	}
	<-r.Context().Done()
	return nil
}

// getStatus reports the current generation's line counts found since index `since` and whether
// the change under review has changed. With check=1 it may run the change
// check first (REQ-SES-014). It is not bound to a generation: the reply names the current one,
// and its facts are that generation's.
func (s *Server) getStatus(ctx context.Context, r h.Request[h.Empty]) (h.Response[reviewapi.Status], error) {
	var since int
	var wsKnown, check bool
	if err := r.Parse(func(p *h.Params) {
		since = p.QueryOr("since", 0, integer)
		wsKnown, check = p.QueryOr("ws_known", false, flag), p.QueryOr("check", false, flag)
	}); err != nil {
		return h.Response[reviewapi.Status]{}, err
	}
	g := s.gen.Load()
	if check {
		s.checkChanged(ctx, g)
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
	return h.OK(out), nil
}

func flag(v string) (bool, error) {
	switch v {
	case "0":
		return false, nil
	case "1":
		return true, nil
	default:
		return false, fmt.Errorf(`%q is not "0" or "1"`, v)
	}
}

func integer(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%q is not an integer", v)
	}
	return n, nil
}

func lineNumber(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%q is not a line number", v)
	}
	return n, nil
}

func (g *generation) fileIndex(v string) (int, error) {
	i, err := strconv.Atoi(v)
	if err != nil || i < 0 || i >= g.snap.FileCount() {
		return 0, refuse(http.StatusNotFound, "unknown file index")
	}
	return i, nil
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
		out.File = &r.Marks.File
	}
	return out
}
