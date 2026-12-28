package server_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
)

type arrangementDTO struct {
	Order []int `json:"order"`
	Rows  []struct {
		File  *int   `json:"file"`
		Label string `json:"label"`
	} `json:"rows"`
	Version uint64 `json:"version"`
}

func (a arrangementDTO) labels() []string {
	var out []string
	for _, r := range a.Rows {
		out = append(out, r.Label)
	}
	return out
}

func (f *fixture) arrangement() arrangementDTO {
	f.t.Helper()
	r := f.do(http.MethodGet, "/api/arrangement?order=tree", "")
	f.mustStatus(r, http.StatusOK, "GET /api/arrangement")
	var a arrangementDTO
	decode(f.t, r.body, &a)
	return a
}

func (f *fixture) arrangementVersion() uint64 {
	f.t.Helper()
	r := f.do(http.MethodGet, "/api/status", "")
	f.mustStatus(r, http.StatusOK, "GET /api/status")
	var st struct {
		Arrangement uint64 `json:"arrangement"`
	}
	decode(f.t, r.body, &st)
	return st.Arrangement
}

func TestHideWhitespaceRearrangesTheFiles(t *testing.T) {
	t.Parallel()
	repo := gittest.NewRepo(t)
	repo.Write("a.txt", "one\ntwo\n")
	repo.Write("b.txt", "one\ntwo\n")
	repo.Commit("base")
	repo.Write("a.txt", "one\n  two\n")
	repo.Write("b.txt", "one\nthree\n")
	repo.Commit("head")
	f := newFixture(t, repo, fixtureOptions{})
	_, stop := f.serveRun()
	defer stop()
	f.generatedMarks()
	f.whitespaceMarks()
	shown := f.arrangement()
	if want := []string{"a.txt", "b.txt"}; !slices.Equal(shown.labels(), want) {
		t.Errorf("rows %q, want %q", shown.labels(), want)
	}
	f.mustStatus(f.do(http.MethodPut, "/api/hide-whitespace", `{"hide":true}`), http.StatusNoContent, "hide whitespace")
	if v := f.arrangementVersion(); v <= shown.Version {
		t.Errorf("the status counter is %d after Hide whitespace, not above %d", v, shown.Version)
	}
	hidden := f.arrangement()
	if want := []string{"b.txt", "Whitespace only", "a.txt"}; !slices.Equal(hidden.labels(), want) {
		t.Errorf("rows with whitespace hidden %q, want %q", hidden.labels(), want)
	}
	if v := f.arrangementVersion(); v != hidden.Version {
		t.Errorf("the status counter is %d after the reload at %d", v, hidden.Version)
	}
}
