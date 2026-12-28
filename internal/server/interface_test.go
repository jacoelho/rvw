package server_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
)

// TestInterfaceChanges covers REQ-NAV-017's data: the session lists each interface change with its
// derived status and its ranges' changed-line marks, and the quotes request returns each range's
// lines in request order.
func TestInterfaceChanges(t *testing.T) {
	t.Parallel()
	r := gittest.NewRepo(t)
	r.Write("a.txt", numberedLines("line", 5))
	r.Commit("base")
	r.Write("a.txt", strings.Replace(numberedLines("line", 5), "line 3\n", "line three\n", 1)+"line 6\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{seed: `{"interface": [
		{"name": "Six", "impact": "additive", "new": {"path": "a.txt", "start": 6, "end": 6}},
		{"name": "Three", "impact": "breaking", "note": "renamed", "old": {"path": "a.txt", "start": 2, "end": 3}, "new": {"path": "a.txt", "start": 3, "end": 3}}
	]}`})
	f.serveHandler()
	type rangeDTO struct {
		File    int    `json:"file"`
		Path    string `json:"path"`
		Start   int    `json:"start"`
		End     int    `json:"end"`
		Changed []bool `json:"changed"`
	}
	type ifaceDTO struct {
		Name   string    `json:"name"`
		Status string    `json:"status"`
		Impact string    `json:"impact"`
		Note   string    `json:"note"`
		Old    *rangeDTO `json:"old"`
		New    *rangeDTO `json:"new"`
	}
	var sess struct {
		Interface []ifaceDTO `json:"interface"`
	}
	resp := f.do(http.MethodGet, "/api/session", "")
	f.mustStatus(resp, http.StatusOK, "session")
	decode(t, resp.body, &sess)
	want := []ifaceDTO{
		{Name: "Six", Status: "added", Impact: "additive", New: &rangeDTO{Path: "a.txt", Start: 6, End: 6, Changed: []bool{true}}},
		{
			Name: "Three", Status: "modified", Impact: "breaking", Note: "renamed",
			Old: &rangeDTO{Path: "a.txt", Start: 2, End: 3, Changed: []bool{false, true}},
			New: &rangeDTO{Path: "a.txt", Start: 3, End: 3, Changed: []bool{true}},
		},
	}
	if !reflect.DeepEqual(sess.Interface, want) {
		t.Fatalf("session interface = %+v; want %+v", sess.Interface, want)
	}

	type quoteDTO struct {
		Code []string `json:"code"`
	}
	type ifaceQuoteDTO struct {
		Old *quoteDTO `json:"old"`
		New *quoteDTO `json:"new"`
	}
	resp = f.do(http.MethodGet, "/api/interface/quotes?"+strings.Repeat("i=x&", 129), "")
	if resp.status != http.StatusBadRequest || strings.TrimSpace(string(resp.body)) != "give 1 to 128 i parameters" {
		t.Errorf("129 wrong indexes: status %d, body %q; want 400 that names the limit", resp.status, resp.body)
	}
	resp = f.do(http.MethodGet, "/api/interface/quotes?i=1&i=0", "")
	f.mustStatus(resp, http.StatusOK, "interface quotes")
	var got []ifaceQuoteDTO
	decode(t, resp.body, &got)
	wantQuotes := []ifaceQuoteDTO{
		{Old: &quoteDTO{Code: []string{"line 2", "line 3"}}, New: &quoteDTO{Code: []string{"line three"}}},
		{New: &quoteDTO{Code: []string{"line 6"}}},
	}
	if !reflect.DeepEqual(got, wantQuotes) {
		t.Errorf("interface quotes = %+v; want %+v", got, wantQuotes)
	}
	for _, q := range []string{"", "?i=2", "?i=-1", "?i=x"} {
		f.mustStatus(f.do(http.MethodGet, "/api/interface/quotes"+q, ""), http.StatusBadRequest, "interface quotes"+q)
	}
}
