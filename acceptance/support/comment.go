//go:build darwin

package support

import (
	"encoding/json/v2"
	"net/http"
	"testing"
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

// Comments returns the review's comments.
func (p *Process) Comments(t *testing.T) []Comment {
	t.Helper()
	reply := p.Do(Request{Method: http.MethodGet, Path: "/api/session"})
	var session struct {
		Comments []Comment `json:"comments"`
	}
	if err := json.Unmarshal([]byte(reply.Body), &session); err != nil {
		t.Fatalf("GET /api/session: status %d: %v: %s", reply.Status, err, reply.Body)
	}
	return session.Comments
}

// WaitComments waits until the review's comments meet condition and returns them. It fails the test,
// with what it waited for and the last comments, after 30 s.
func (p *Process) WaitComments(t *testing.T, what string, condition func([]Comment) bool) []Comment {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		comments := p.Comments(t)
		if condition(comments) {
			return comments
		}
		if time.Now().After(deadline) {
			t.Fatalf("the review did not hold %s within %v; comments: %+v", what, waitLimit, comments)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
