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
		File  int    `json:"file"`
		Path  string `json:"path"`
		Start int    `json:"start"`
		End   int    `json:"end"`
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
		{Name: "Six", Status: "added", Impact: "additive", New: &rangeDTO{Path: "a.txt", Start: 6, End: 6}},
		{
			Name: "Three", Status: "modified", Impact: "breaking", Note: "renamed",
			Old: &rangeDTO{Path: "a.txt", Start: 2, End: 3},
			New: &rangeDTO{Path: "a.txt", Start: 3, End: 3},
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

// TestQuoteRows checks that a repeated line can share a row only with its patch counterpart.
func TestQuoteRows(t *testing.T) {
	t.Parallel()
	r := gittest.NewRepo(t)
	r.Write("a.txt", "first\nsame\nold one\nmiddle\nsame\nold two\nend\n")
	r.Write("b.txt", "first\nsame\nold other\n")
	r.Write("c.txt", "old A\nold B\n")
	r.Commit("base")
	r.Write("a.txt", "added\nfirst\nsame\nnew one\nmiddle\nsame\nnew two\nend\n")
	r.Write("b.txt", "first\nsame\nnew other\n")
	r.Write("c.txt", "new A\nnew B\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{seed: `{"interface":[
		{"name":"shift","old":{"path":"a.txt","start":2,"end":4},"new":{"path":"a.txt","start":3,"end":5}},
		{"name":"repeat","old":{"path":"a.txt","start":2,"end":3},"new":{"path":"a.txt","start":6,"end":7}},
		{"name":"other","old":{"path":"a.txt","start":2,"end":3},"new":{"path":"b.txt","start":2,"end":3}},
		{"name":"partial","old":{"path":"c.txt","start":2,"end":2},"new":{"path":"c.txt","start":1,"end":2}},
		{"name":"leading new","old":{"path":"a.txt","start":3,"end":3},"new":{"path":"a.txt","start":2,"end":4}},
		{"name":"leading old","old":{"path":"a.txt","start":1,"end":4},"new":{"path":"a.txt","start":3,"end":4}},
		{"name":"added","new":{"path":"a.txt","start":1,"end":1}},
		{"name":"removed","old":{"path":"a.txt","start":3,"end":3}}
	]}`})
	f.serveHandler()
	resp := f.do(http.MethodGet, "/api/interface/quotes?i=0&i=1&i=2&i=3&i=4&i=5&i=6&i=7", "")
	f.mustStatus(resp, http.StatusOK, "quote rows")
	type row struct {
		Old     int      `json:"old"`
		New     int      `json:"new"`
		Changed bool     `json:"changed"`
		Words   [][2]int `json:"words"`
	}
	var got []struct {
		Rows []row `json:"rows"`
	}
	decode(t, resp.body, &got)
	removed := row{Old: 3, Changed: true, Words: [][2]int{{0, 3}}}
	added := row{New: 4, Changed: true, Words: [][2]int{{0, 3}}}
	for i, want := range [][]row{
		{{Old: 2, New: 3}, removed, added, {Old: 4, New: 5}},
		{{Old: 2}, {Old: 3, Changed: true}, {New: 6}, {New: 7, Changed: true}},
		{{Old: 2}, {Old: 3, Changed: true}, {New: 2}, {New: 3, Changed: true}},
		{{Old: 2, Changed: true, Words: [][2]int{{0, 3}}}, {New: 1, Changed: true}, {New: 2, Changed: true, Words: [][2]int{{0, 3}}}},
		{{New: 2}, {New: 3}, removed, added},
		{{Old: 1}, {Old: 2, New: 3}, removed, added, {Old: 4}},
		{{New: 1, Changed: true}},
		{{Old: 3, Changed: true}},
	} {
		if !reflect.DeepEqual(got[i].Rows, want) {
			t.Errorf("quote %d rows = %+v, want %+v", i, got[i].Rows, want)
		}
	}
}

func TestQuoteMatchesAcrossClippedRuns(t *testing.T) {
	t.Parallel()
	r := gittest.NewRepo(t)
	prefix := "var " + strings.Repeat("x", 491) + " = "
	r.Write("a.txt", "func CreateUser(id int) error\nkeep\n"+prefix+"before\n")
	r.Commit("base")
	r.Write("a.txt", "func CreateOrg(user int) error\nfunc CreateUser(id string) error\nkeep\n"+prefix+"after\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{seed: `{"interface":[
		{"name":"insertion hidden","old":{"path":"a.txt","start":1,"end":1},"new":{"path":"a.txt","start":2,"end":2}},
		{"name":"match hidden","old":{"path":"a.txt","start":1,"end":1},"new":{"path":"a.txt","start":1,"end":1}},
		{"name":"word cut","old":{"path":"a.txt","start":3,"end":3},"new":{"path":"a.txt","start":4,"end":4}}
	]}`})
	f.serveHandler()
	resp := f.do(http.MethodGet, "/api/interface/quotes?i=0&i=1&i=2", "")
	f.mustStatus(resp, http.StatusOK, "clipped quotes")
	type row struct {
		Changed bool     `json:"changed"`
		Words   [][2]int `json:"words"`
	}
	var got []struct {
		Rows []row `json:"rows"`
	}
	decode(t, resp.body, &got)
	for i, want := range [][]row{
		{{true, [][2]int{{19, 22}}}, {true, [][2]int{{19, 25}}}},
		{{true, nil}, {true, nil}},
		{{true, [][2]int{{498, 500}}}, {true, [][2]int{{498, 500}}}},
	} {
		if !reflect.DeepEqual(got[i].Rows, want) {
			t.Errorf("quote %d rows = %+v, want %+v", i, got[i].Rows, want)
		}
	}
}
