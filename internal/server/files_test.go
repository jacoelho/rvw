package server_test

import (
	"net/http"
	"slices"
	"testing"
)

func (f *fixture) rankedPaths(query string) []string {
	f.t.Helper()
	r := f.do(http.MethodGet, "/api/files"+query, "")
	f.mustStatus(r, http.StatusOK, "GET /api/files"+query)
	var reply struct {
		Files []struct {
			File int `json:"file"`
		} `json:"files"`
	}
	decode(f.t, r.body, &reply)
	files := f.session().Files
	var paths []string
	for _, m := range reply.Files {
		paths = append(paths, files[m.File].NewPath)
	}
	return paths
}

func TestFileSearchKeepsTheRequestedOrder(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.write("README", "one\n")
	repo.commit("base")
	repo.write("a/store.go", "package a\n")
	repo.write("b/store.go", "package b\n")
	repo.commit("head")
	f := newFixture(t, repo, fixtureOptions{seed: `{"steps":[{"title":"Start here","note":"why","files":["b/store.go"]}]}`})
	_, stop := f.serveRun()
	defer stop()
	agent, tree := []string{"b/store.go", "a/store.go"}, []string{"a/store.go", "b/store.go"}
	for query, want := range map[string][]string{
		"?q=store":            agent,
		"?q=store&order=tree": tree,
		"?q=&order=tree":      tree,
		"":                    agent,
		"?q=zzz":              nil,
	} {
		if got := f.rankedPaths(query); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", query, got, want)
		}
	}
	f.mustStatus(f.do(http.MethodGet, "/api/files?q=store&order=x", ""), http.StatusBadRequest, "an unknown order")
}
