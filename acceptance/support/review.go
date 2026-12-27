//go:build darwin

package support

import (
	"fmt"
	"net/http"
	"time"
)

// Comment is a comment as GET /api/session holds it.
type Comment struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Body   string `json:"body"`
	Target Target `json:"target"`
}

// Target is what a comment is on. A comment on one line has Line, and one on a range Start and End.
type Target struct {
	Kind  string `json:"target"`
	Path  string `json:"path"`
	Side  string `json:"side"`
	Line  int    `json:"line"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// CreateComment saves a comment that the review does not hold yet; document is the body of the request.
func (p *Process) CreateComment(id, document string) {
	p.t.Helper()
	path := "/api/comments/" + id
	reply := p.Do(Request{Method: http.MethodPut, Path: path, Body: document, Header: http.Header{"If-None-Match": {"*"}}})
	if reply.Status != http.StatusOK {
		p.t.Fatalf("PUT %s: status %d, want 200; body %s", path, reply.Status, reply.Body)
	}
}

// Comments returns the review's comments.
func (p *Process) Comments() []Comment {
	p.t.Helper()
	var session struct {
		Comments []Comment `json:"comments"`
	}
	p.Get("/api/session", &session)
	return session.Comments
}

// CommentBodies returns the text of each of the review's comments.
func (p *Process) CommentBodies() []string {
	p.t.Helper()
	comments := p.Comments()
	bodies := make([]string, len(comments))
	for i, comment := range comments {
		bodies[i] = comment.Body
	}
	return bodies
}

// Summary returns the review's summary.
func (p *Process) Summary() string {
	p.t.Helper()
	var session struct {
		Summary string `json:"summary"`
	}
	p.Get("/api/session", &session)
	return session.Summary
}

// PutSummary replaces the review's summary.
func (p *Process) PutSummary(summary string) {
	p.t.Helper()
	p.Must(http.MethodPut, "/api/summary", fmt.Sprintf(`{"summary":%q}`, summary), http.StatusNoContent)
}

// WaitComments waits until the review's comments meet condition and returns them. It fails the test,
// with what it waited for and the last comments, after 30 s.
func (p *Process) WaitComments(what string, condition func([]Comment) bool) []Comment {
	p.t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		comments := p.Comments()
		if condition(comments) {
			return comments
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("the review did not hold %s within %v; comments: %+v", what, waitLimit, comments)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
