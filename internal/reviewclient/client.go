// Package reviewclient is the Go client of the review server's API. It owns the session token and the
// meaning of status codes; internal/reviewapi owns the bodies.
package reviewclient

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jacoelho/rvw/internal/reviewapi"
)

// maxReply bounds a reply's body. The largest is one file's diff, whose lines the server bounds.
const maxReply = 256 << 20

const maxReason = 4 << 10

// Errors that a caller handles. Any other error is a *RefusedError or a failed connection.
var (
	// ErrSuperseded: the review moved to another generation. Load the session again.
	ErrSuperseded = errors.New("the review moved to a new snapshot")
	// ErrStaleEdit: the comment is not at the version the request named. Load the draft again.
	ErrStaleEdit = errors.New("the comment was changed elsewhere")
	// ErrEnded: the review was sent, discarded or ended.
	ErrEnded = errors.New("the review has ended")
)

// RefusedError is a reply that refuses a request for a reason of its own.
type RefusedError struct {
	// Reason is the server's text. It may quote reviewed code.
	Reason string
	Status int
}

func (e *RefusedError) Error() string {
	if e.Reason == "" {
		return http.StatusText(e.Status)
	}
	return e.Reason
}

// Client talks to one running review. It is safe for concurrent use and never retries a request.
type Client struct {
	http  *http.Client
	base  string
	token string
}

// New returns a client for the review URL that rvw recorded. It does no I/O. Its error never holds the
// URL, which contains the session token.
func New(reviewURL string) (*Client, error) {
	u, err := url.Parse(reviewURL)
	if err != nil {
		return nil, errors.New("the review URL is malformed")
	}
	addr, err := netip.ParseAddrPort(u.Host)
	if err != nil || !addr.Addr().IsLoopback() || u.Scheme != "http" {
		return nil, errors.New("the review URL does not name a loopback address")
	}
	token, ok := strings.CutPrefix(u.Fragment, "token=")
	if !ok || token == "" {
		return nil, errors.New("the review URL has no session token")
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	return &Client{
		base: "http://" + u.Host, token: token,
		http: &http.Client{
			// No proxy: the environment must not send the token anywhere else.
			Transport:     &http.Transport{DialContext: dialer.DialContext, DisableCompression: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Session returns the review as it is now.
func (c *Client) Session(ctx context.Context) (reviewapi.Session, error) {
	var s reviewapi.Session
	err := c.do(ctx, call{method: http.MethodGet, path: "/api/session"}, &s)
	return s, err
}

// StatusQuery says what a Status reply leaves out and what the server does for it.
type StatusQuery struct {
	// Counts is the last reply's Next, 0 at first. The reply has only the line counts found after that.
	Counts int
	// HasWhitespace reports that the client has the marks of a reply whose WhitespaceDone was set.
	HasWhitespace bool
	// Check has the server look, at most once in an interval of its own, whether the change under review has
	// changed since the snapshot. The reply waits for that, so ask only when nothing else in it is urgent and
	// the human can see the review.
	Check bool
}

// Status returns the review's progress.
func (c *Client) Status(ctx context.Context, sq StatusQuery) (reviewapi.Status, error) {
	var s reviewapi.Status
	q := url.Values{"since": {strconv.Itoa(sq.Counts)}}
	if sq.HasWhitespace {
		q.Set("ws_known", "1")
	}
	if sq.Check {
		q.Set("check", "1")
	}
	err := c.do(ctx, call{method: http.MethodGet, path: "/api/status", query: q}, &s)
	return s, err
}

// Cancel discards the review and its draft, and ends it.
func (c *Client) Cancel(ctx context.Context) error {
	return c.do(ctx, call{method: http.MethodPost, path: "/api/cancel"}, nil)
}

// holdRetry is the wait before Hold connects again. holdTries is how many connections in a row may be
// refused before Hold takes the review to be gone.
const (
	holdRetry = 200 * time.Millisecond
	holdTries = 3
)

// Hold keeps this client counted as open until ctx ends, connecting again when the connection breaks.
// It always returns an error: ErrEnded when the review ends, and the connection's error when nothing
// answers any more, which means that rvw was killed.
func (c *Client) Hold(ctx context.Context) error {
	refused := 0
	for {
		err := c.holdOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err == nil:
			return ErrEnded
		case errors.Is(err, syscall.ECONNREFUSED):
			if refused++; refused == holdTries {
				return fmt.Errorf("the review no longer answers: %w", err)
			}
		default:
			if _, ok := errors.AsType[*RefusedError](err); ok {
				return err
			}
			refused = 0
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(holdRetry):
		}
	}
}

// holdOnce returns nil when the server ended the reply, which it does when the review ends.
func (c *Client) holdOnce(ctx context.Context) error {
	resp, err := c.send(ctx, call{method: http.MethodGet, path: "/api/presence"})
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, resp.Body)
	return errors.Join(err, resp.Body.Close())
}

// At returns the calls that read or change generation id, which is Session.Generation. It does no I/O.
func (c *Client) At(id uint64) Generation { return Generation{client: c, id: id} }

// Generation is one snapshot of the review. Its calls return ErrSuperseded once the review has moved to
// another. File arguments are indexes into its Session.Files.
type Generation struct {
	client *Client
	id     uint64
}

// ID returns the generation's number.
func (g Generation) ID() uint64 { return g.id }

func (g Generation) get(ctx context.Context, path string, query url.Values, reply any) error {
	return g.client.do(ctx, call{method: http.MethodGet, path: path, query: query, generation: g.id}, reply)
}

// Arrangement returns the changed-file list in order o, with the rows that filter leaves.
func (g Generation) Arrangement(ctx context.Context, o reviewapi.Order, filter string) (reviewapi.Arrangement, error) {
	var a reviewapi.Arrangement
	err := g.get(ctx, "/api/arrangement", url.Values{"order": {string(o)}, "filter": {filter}}, &a)
	return a, err
}

// FileQuery selects the diff of a file.
type FileQuery struct {
	// Scope reviewapi.ScopeSince asks for the interdiff since the previously viewed version. The reply's Scope
	// tells whether there is one.
	Scope reviewapi.FileScope
	// File is the index in Session.Files.
	File int
	// MarkWhitespace asks for the reply's WsOnly.
	MarkWhitespace bool
}

func shownFile(file int, scope reviewapi.FileScope) url.Values {
	return url.Values{"i": {strconv.Itoa(file)}, "scope": {string(scope)}}
}

// File returns the diff of a file.
func (g Generation) File(ctx context.Context, fq FileQuery) (reviewapi.FileDiff, error) {
	var d reviewapi.FileDiff
	q := shownFile(fq.File, fq.Scope)
	if fq.MarkWhitespace {
		q.Set("ws", "1")
	}
	err := g.get(ctx, "/api/file", q, &d)
	return d, err
}

// Context returns the lines from..to of a file, numbered on the new side, that the diff of that scope leaves
// out.
func (g Generation) Context(ctx context.Context, file int, scope reviewapi.FileScope, from, to int) (reviewapi.ContextLines, error) {
	var lines reviewapi.ContextLines
	q := shownFile(file, scope)
	q.Set("from", strconv.Itoa(from))
	q.Set("to", strconv.Itoa(to))
	err := g.get(ctx, "/api/file/context", q, &lines)
	return lines, err
}

// Symbols returns the changed declarations of a file as the diff of that scope shows it.
func (g Generation) Symbols(ctx context.Context, file int, scope reviewapi.FileScope) (reviewapi.Symbols, error) {
	var symbols reviewapi.Symbols
	err := g.get(ctx, "/api/file/symbols", shownFile(file, scope), &symbols)
	return symbols, err
}

// Definitions returns what the names on a line of one side of a file mean. It may take the time a language
// server needs to load the project; ending ctx stops the server.
func (g Generation) Definitions(ctx context.Context, file int, side reviewapi.Side, line int) (reviewapi.Definitions, error) {
	var found reviewapi.Definitions
	q := url.Values{"i": {strconv.Itoa(file)}, "side": {string(side)}, "line": {strconv.Itoa(line)}}
	err := g.get(ctx, "/api/file/definitions", q, &found)
	return found, err
}

// Code returns the lines of a whole file of one side of the snapshot, numbered as new lines.
func (g Generation) Code(ctx context.Context, side reviewapi.Side, path string) (reviewapi.ContextLines, error) {
	var code reviewapi.ContextLines
	err := g.get(ctx, "/api/code", url.Values{"side": {string(side)}, "path": {path}}, &code)
	return code, err
}

// Files returns the files whose path matches query, best first. Order o decides between equal matches.
func (g Generation) Files(ctx context.Context, query string, o reviewapi.Order) (reviewapi.Files, error) {
	var files reviewapi.Files
	err := g.get(ctx, "/api/files", url.Values{"q": {query}, "order": {string(o)}}, &files)
	return files, err
}

// Search returns the lines of the changed files that hold text, which must keep to Session.Search.
func (g Generation) Search(ctx context.Context, text string) (reviewapi.SearchResult, error) {
	var found reviewapi.SearchResult
	err := g.get(ctx, "/api/search", url.Values{"q": {text}}, &found)
	return found, err
}

// ReportQuery selects rows of the report on interface changes. The zero value asks for the first rows of all.
type ReportQuery struct {
	// Row, when set, asks about one change of the agent, by its index in Session.Interface.
	Row *int
	// Filter is reviewapi.FilterAll when empty.
	Filter reviewapi.ReportFilter
	// Package leaves the rows of one package, unless it is empty.
	Package string
	// Offset is the first row, and Limit the most rows; 0 leaves the limit to the server.
	Offset, Limit int
}

// Report returns rows of the report on interface changes, and the counts of all of it.
func (g Generation) Report(ctx context.Context, rq ReportQuery) (reviewapi.ReportPage, error) {
	q := url.Values{}
	if rq.Filter != "" {
		q.Set("filter", string(rq.Filter))
	}
	if rq.Package != "" {
		q.Set("package", rq.Package)
	}
	if rq.Row != nil {
		q.Set("row", strconv.Itoa(*rq.Row))
	}
	if rq.Offset != 0 {
		q.Set("offset", strconv.Itoa(rq.Offset))
	}
	if rq.Limit != 0 {
		q.Set("limit", strconv.Itoa(rq.Limit))
	}
	var page reviewapi.ReportPage
	err := g.get(ctx, "/api/interface/derived", q, &page)
	return page, err
}

// InterfaceQuote returns the code of one of the agent's interface changes, by its index in Session.Interface.
func (g Generation) InterfaceQuote(ctx context.Context, change int) (reviewapi.InterfaceQuote, error) {
	return g.quote(ctx, "/api/interface/quotes", "i", change)
}

// DerivedQuote returns the code of one of the changes that rvw found, by the ReportRow.Index of its row.
func (g Generation) DerivedQuote(ctx context.Context, change int) (reviewapi.InterfaceQuote, error) {
	return g.quote(ctx, "/api/interface/derived/quotes", "d", change)
}

func (g Generation) quote(ctx context.Context, path, parameter string, change int) (reviewapi.InterfaceQuote, error) {
	var quotes []reviewapi.InterfaceQuote
	if err := g.get(ctx, path, url.Values{parameter: {strconv.Itoa(change)}}, &quotes); err != nil {
		return reviewapi.InterfaceQuote{}, err
	}
	if len(quotes) != 1 {
		return reviewapi.InterfaceQuote{}, fmt.Errorf("the reply of %s has %d quotes, want 1", path, len(quotes))
	}
	return quotes[0], nil
}

// Packages returns which Go packages of the repository import which.
func (g Generation) Packages(ctx context.Context) (reviewapi.PackageGraph, error) {
	var graph reviewapi.PackageGraph
	err := g.get(ctx, "/api/packages", nil, &graph)
	return graph, err
}

// Draft returns the comments and the other parts of the review that its clients change.
func (g Generation) Draft(ctx context.Context) (reviewapi.Draft, error) {
	var d reviewapi.Draft
	err := g.get(ctx, "/api/draft", nil, &d)
	return d, err
}

// CreateComment adds a comment. The caller chooses the id, so that a call whose reply was lost can be made
// again: the server then returns the comment that the first call made. ErrStaleEdit means that another
// comment has the id.
func (g Generation) CreateComment(ctx context.Context, id string, at reviewapi.Placement, body string) (reviewapi.Comment, error) {
	var c reviewapi.Comment
	err := g.client.do(ctx, call{
		method: http.MethodPut, path: commentPath(id), generation: g.id,
		body: reviewapi.CreateComment{Target: &at, Body: body}, condition: "If-None-Match", tag: "*",
	}, &c)
	return c, err
}

// UpdateComment replaces the body of a comment that the caller knows at version.
func (g Generation) UpdateComment(ctx context.Context, id string, version int64, body string) (reviewapi.Comment, error) {
	var c reviewapi.Comment
	err := g.client.do(ctx, call{
		method: http.MethodPut, path: commentPath(id), generation: g.id,
		body: reviewapi.EditComment{Body: body}, condition: "If-Match", tag: versionTag(version),
	}, &c)
	return c, err
}

// DeleteComment removes a comment that the caller knows at version. A comment that is gone already is no
// error.
func (g Generation) DeleteComment(ctx context.Context, id string, version int64) error {
	return g.client.do(ctx, call{
		method: http.MethodDelete, path: commentPath(id), generation: g.id, condition: "If-Match", tag: versionTag(version),
	}, nil)
}

// DeleteComments removes comments that the caller knows at these versions, all of them or none.
func (g Generation) DeleteComments(ctx context.Context, comments []reviewapi.CommentVersion) error {
	return g.client.do(ctx, call{
		method: http.MethodPost, path: "/api/comments/delete", generation: g.id, body: reviewapi.DeleteComments{Comments: comments},
	}, nil)
}

// SetViewed marks files viewed, or not viewed.
func (g Generation) SetViewed(ctx context.Context, files []int, viewed bool) error {
	return g.client.do(ctx, call{
		method: http.MethodPut, path: "/api/viewed", generation: g.id, body: reviewapi.SetViewed{Files: files, Viewed: viewed},
	}, nil)
}

// SetHideWhitespace sets whether the review hides changes that are only in whitespace.
func (g Generation) SetHideWhitespace(ctx context.Context, hide bool) error {
	return g.client.do(ctx, call{
		method: http.MethodPut, path: "/api/hide-whitespace", generation: g.id, body: reviewapi.SetHideWhitespace{Hide: hide},
	}, nil)
}

// CopyEarlier adds a comment with the text of a comment of an earlier review. The caller chooses id, as for
// CreateComment. A copy that exists already is returned instead.
func (g Generation) CopyEarlier(ctx context.Context, earlier, id string) (reviewapi.Comment, error) {
	var c reviewapi.Comment
	err := g.client.do(ctx, call{
		method: http.MethodPost, path: "/api/earlier/" + url.PathEscape(earlier) + "/copy", generation: g.id, body: reviewapi.CopyEarlier{ID: id},
	}, &c)
	return c, err
}

// Refresh has the server take a new snapshot of the change. Unless the reply says that nothing changed, the
// review moves to another generation.
func (g Generation) Refresh(ctx context.Context) (reviewapi.Refresh, error) {
	var r reviewapi.Refresh
	err := g.client.do(ctx, call{method: http.MethodPost, path: "/api/refresh", generation: g.id}, &r)
	return r, err
}

// SetSummary replaces the summary of the review.
func (g Generation) SetSummary(ctx context.Context, summary string) error {
	return g.client.do(ctx, call{
		method: http.MethodPut, path: "/api/summary", generation: g.id, body: reviewapi.SetSummary{Summary: summary},
	}, nil)
}

// Result returns the review as Finish would send it now, as Markdown.
func (g Generation) Result(ctx context.Context) (text string, err error) {
	const path = "/api/result.md"
	resp, err := g.client.send(ctx, call{method: http.MethodGet, path: path, generation: g.id})
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	data, err := io.ReadAll(http.MaxBytesReader(nil, resp.Body, maxReply))
	if err != nil {
		return "", fmt.Errorf("read the reply of %s: %w", path, err)
	}
	return string(data), nil
}

// Finish sends the review to the agent and ends it, also when the agent did not get it, which the reply
// tells. An error other than ErrSuperseded, ErrEnded and *RefusedError leaves open whether it was sent.
func (g Generation) Finish(ctx context.Context) (reviewapi.Delivery, error) {
	var d reviewapi.Delivery
	err := g.client.do(ctx, call{method: http.MethodPost, path: "/api/finish", generation: g.id}, &d)
	return d, err
}

func commentPath(id string) string { return "/api/comments/" + url.PathEscape(id) }

func versionTag(version int64) string { return strconv.Quote(strconv.FormatInt(version, 10)) }

// call is one request. A zero generation names none, and an empty condition header sends none.
type call struct {
	body       any
	query      url.Values
	method     string
	path       string
	condition  string
	tag        string
	generation uint64
}

// do sends the call and decodes its reply into reply, a pointer, or nil for a reply without a body.
func (c *Client) do(ctx context.Context, q call, reply any) (err error) {
	resp, err := c.send(ctx, q)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if reply == nil {
		return nil
	}
	if err := json.UnmarshalRead(http.MaxBytesReader(nil, resp.Body, maxReply), reply, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("read the reply of %s: %w", q.path, err)
	}
	return nil
}

// send returns the reply of a call that succeeded; the caller closes its body.
func (c *Client) send(ctx context.Context, q call) (*http.Response, error) {
	var body io.Reader = http.NoBody
	if q.body != nil {
		data, err := json.Marshal(q.body)
		if err != nil {
			return nil, fmt.Errorf("encode the request to %s: %w", q.path, err)
		}
		body = bytes.NewReader(data)
	}
	target := c.base + q.path
	if len(q.query) > 0 {
		target += "?" + q.query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, q.method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if q.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if q.condition != "" {
		req.Header.Set(q.condition, q.tag)
	}
	if q.generation != 0 {
		req.Header.Set(reviewapi.GenerationHeader, strconv.FormatUint(q.generation, 10))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	return nil, errors.Join(refusal(resp), resp.Body.Close())
}

// refusal is the error that an unsuccessful reply stands for.
func refusal(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusGone:
		return ErrEnded
	case resp.StatusCode == http.StatusPreconditionFailed:
		return ErrStaleEdit
	case resp.StatusCode == http.StatusConflict && resp.Header.Get(reviewapi.GenerationHeader) != "":
		return ErrSuperseded
	}
	reason, err := io.ReadAll(io.LimitReader(resp.Body, maxReason))
	if err != nil {
		return fmt.Errorf("read why the review refused the request: %w", err)
	}
	return &RefusedError{Status: resp.StatusCode, Reason: strings.TrimSpace(string(reason))}
}
