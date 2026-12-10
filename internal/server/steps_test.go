package server_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestSessionReportsSteps covers REQ-SES-016: the session names each seed step's files by index,
// and a session without steps has no steps member.
func TestSessionReportsSteps(t *testing.T) {
	t.Parallel()
	seed := `{"steps":[{"title":"Rename the line","note":"why","files":["a.txt"]}]}`
	f := newFixture(t, smallRepo(t), fixtureOptions{seed: seed})
	f.serveHandler()
	s := f.session()
	if len(s.Steps) != 1 || s.Steps[0].Title != "Rename the line" || s.Steps[0].Note != "why" ||
		!slices.Equal(s.Steps[0].Files, []int{s.fileIndex(t, "a.txt")}) {
		t.Errorf("steps %+v, want one step naming a.txt", s.Steps)
	}

	plain := newFixture(t, smallRepo(t), fixtureOptions{})
	plain.serveHandler()
	r := plain.do(http.MethodGet, "/api/session", "")
	plain.mustStatus(r, http.StatusOK, "GET /api/session")
	if strings.Contains(string(r.body), `"steps"`) {
		t.Errorf("a session without steps has a steps member: %s", r.body)
	}
}
