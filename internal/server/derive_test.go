package server_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
	"github.com/jacoelho/rvw/internal/source"
)

// extractor reports one breaking change to F in a.go and one in untouched.go once release closes,
// recording the files it was asked about.
type extractor struct {
	release chan struct{}
	asked   chan []iface.File
}

func (extractor) Language() language.ID { return language.Go }

func (extractor) Packages(files []iface.File) []string { return interfaces.Extractor{}.Packages(files) }

func (e extractor) Extract(ctx context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
	e.asked <- req.Files
	select {
	case <-e.release:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	return []iface.Extracted{
			{Package: "m", Name: "F", Status: iface.Modified, Impact: iface.ImpactBreaking, Messages: []string{"changed type"},
				Old: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 2, End: 3}}, New: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 2, End: 3}}},
			{Package: "m", Name: "U", Status: iface.Removed, Impact: iface.ImpactBreaking,
				Old: &iface.Site{Path: "untouched.go", Lines: source.LineRange{Start: 1, End: 1}}},
		}, []iface.NotDerived{{Package: "m/b", Reason: "b.go:1: undefined: x"}},
		nil
}

type derivedRangeDTO struct {
	File    *int   `json:"file"`
	Path    string `json:"path"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Changed []bool `json:"changed"`
}

type derivedDTO struct {
	Package  string           `json:"package"`
	Name     string           `json:"name"`
	Status   string           `json:"status"`
	Impact   string           `json:"impact"`
	Messages []string         `json:"messages"`
	Old      *derivedRangeDTO `json:"old"`
	New      *derivedRangeDTO `json:"new"`
}

type rowDTO struct {
	Derived   *derivedDTO `json:"derived"`
	Agent     []int       `json:"agent"`
	Disagrees []int       `json:"disagrees"`
}

type derivationDTO struct {
	State      string   `json:"state"`
	Error      string   `json:"error"`
	Rows       []rowDTO `json:"rows"`
	NotDerived []struct {
		Package string `json:"package"`
		Reason  string `json:"reason"`
	} `json:"not_derived"`
}

func (f *fixture) derivation() derivationDTO {
	f.t.Helper()
	resp := f.do(http.MethodGet, "/api/interface/derived", "")
	f.mustStatus(resp, http.StatusOK, "derived")
	var d derivationDTO
	decode(f.t, resp.body, &d)
	return d
}

// TestDerivedInterface covers REQ-SES-019 and REQ-NAV-019: the session says rvw derives, the
// derived rows show the agent's entries alone while derivation runs, then join each derived change
// with the agent's entries it overlaps and name those that disagree on breaking; a range in a file
// the change does not touch has no file and no marks; quotes cover ranges in changed files.
func TestDerivedInterface(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	r.write("go.mod", "module m\n")
	r.write("a.go", "package m\n\nfunc F() {}\n")
	r.write("notes.txt", "x\n")
	r.commit("base")
	r.write("a.go", "package m\n\nfunc F(int) {}\n")
	r.write("notes.txt", "y\n")
	r.commit("head")
	ex := extractor{release: make(chan struct{}), asked: make(chan []iface.File, 1)}
	f := newFixture(t, r, fixtureOptions{
		extractors: goOnly(t, ex),
		seed: `{"interface": [
			{"name": "F", "impact": "additive", "new": {"path": "a.go", "start": 3, "end": 3}},
			{"name": "notes", "impact": "breaking", "new": {"path": "notes.txt", "start": 1, "end": 1}}
		]}`,
	})
	f.serveRun()

	var sess struct {
		Derives bool `json:"derives"`
	}
	resp := f.do(http.MethodGet, "/api/session", "")
	f.mustStatus(resp, http.StatusOK, "session")
	decode(t, resp.body, &sess)
	if !sess.Derives {
		t.Error("session derives = false; want true with a changed Go file")
	}
	select {
	case files := <-ex.asked:
		if paths := filePaths(files); !slices.Equal(paths, []string{"a.go"}) {
			t.Errorf("extractor asked about %q; want a.go alone", paths)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the extractor was not called")
	}
	if d := f.derivation(); d.State != "running" || len(d.Rows) != 2 || d.Rows[0].Derived != nil {
		t.Errorf("derivation while running = %+v; want the two agent rows alone", d)
	}
	if got := f.statusDerivation(); got != "running" {
		t.Errorf("status derivation = %q; want running", got)
	}
	close(ex.release)
	d := waitDerived(t, f)
	one := 0
	want := []rowDTO{
		{Derived: &derivedDTO{
			Package: "m", Name: "F", Status: "modified", Impact: "breaking", Messages: []string{"changed type"},
			Old: &derivedRangeDTO{File: &one, Path: "a.go", Start: 2, End: 3, Changed: []bool{false, true}},
			New: &derivedRangeDTO{File: &one, Path: "a.go", Start: 2, End: 3, Changed: []bool{false, true}},
		}, Agent: []int{0}, Disagrees: []int{0}},
		{Derived: &derivedDTO{
			Package: "m", Name: "U", Status: "removed", Impact: "breaking", Messages: []string{},
			Old: &derivedRangeDTO{Path: "untouched.go", Start: 1, End: 1},
		}, Agent: []int{}},
		{Agent: []int{1}},
	}
	if !reflect.DeepEqual(d.Rows, want) {
		t.Errorf("derived rows =\n%s\nwant\n%s", mustJSON(t, d.Rows), mustJSON(t, want))
	}
	if len(d.NotDerived) != 1 || d.NotDerived[0].Package != "m/b" {
		t.Errorf("not derived = %+v; want m/b", d.NotDerived)
	}

	type quoteDTO struct {
		Code []string `json:"code"`
	}
	type pairDTO struct {
		Old *quoteDTO `json:"old"`
		New *quoteDTO `json:"new"`
	}
	resp = f.do(http.MethodGet, "/api/interface/derived/quotes?d=1&d=0", "")
	f.mustStatus(resp, http.StatusOK, "derived quotes")
	var quotes []pairDTO
	decode(t, resp.body, &quotes)
	wantQuotes := []pairDTO{{}, {Old: &quoteDTO{Code: []string{"", "func F() {}"}}, New: &quoteDTO{Code: []string{"", "func F(int) {}"}}}}
	if !reflect.DeepEqual(quotes, wantQuotes) {
		t.Errorf("derived quotes = %s; want %s", mustJSON(t, quotes), mustJSON(t, wantQuotes))
	}
	for _, q := range []string{"", "?d=2", "?d=-1", "?d=x"} {
		f.mustStatus(f.do(http.MethodGet, "/api/interface/derived/quotes"+q, ""), http.StatusBadRequest, "derived quotes"+q)
	}
}

// TestDerivedNothingEligible covers REQ-SES-019: with no changed file an extractor reads, rvw
// does not derive and the derivation is done at once.
func TestDerivedNothingEligible(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	r.write("notes.txt", "x\n")
	r.commit("base")
	r.write("notes.txt", "y\n")
	r.commit("head")
	ex := extractor{release: make(chan struct{}), asked: make(chan []iface.File, 1)}
	f := newFixture(t, r, fixtureOptions{extractors: goOnly(t, ex)})
	f.serveRun()
	resp := f.do(http.MethodGet, "/api/session", "")
	f.mustStatus(resp, http.StatusOK, "session")
	if strings.Contains(string(resp.body), `"derives"`) {
		t.Error("session has derives; want none")
	}
	if d := f.derivation(); d.State != "done" || len(d.Rows) != 0 {
		t.Errorf("derivation = %+v; want done with no rows", d)
	}
}

// extractFunc is a Go extractor that calls itself, naming packages as the real one does.
type extractFunc func(ctx context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error)

func (extractFunc) Language() language.ID { return language.Go }

func (extractFunc) Packages(files []iface.File) []string {
	return interfaces.Extractor{}.Packages(files)
}

func (e extractFunc) Extract(ctx context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
	return e(ctx, req)
}

// goOnly is the extractors of a fixture whose one extractor derives Go.
func goOnly(t *testing.T, e iface.Extractor) iface.Extractors {
	t.Helper()
	x, err := iface.NewExtractors(e)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// spreadRepo is a change to a Go file at the root, a test-only Go package p, and a Go file in q
// renamed to a text file in r.
func spreadRepo(t *testing.T) *testRepo {
	t.Helper()
	r := newTestRepo(t)
	r.write("go.mod", "module m\n")
	r.write("a.go", "package m\n\nfunc F() {}\n")
	r.write("p/p_test.go", "package p\n\nfunc helper() {}\n")
	r.write("q/x.go", "package q\n\n// X is long enough for git to pair the rename.\nfunc X() {}\n")
	r.write("go.sum", "")
	r.write("vendor/v/v.go", "package v\n")
	r.commit("base")
	r.write("vendor/v/v.go", "package v\n\nfunc V() {}\n")
	r.write("a.go", "package m\n\nfunc F(int) {}\n")
	r.write("p/p_test.go", "package p\n\nfunc helper(int) {}\n")
	r.remove("q/x.go")
	r.write("r/x.txt", "package q\n\n// X is long enough for git to pair the rename.\nfunc X() {}\n")
	r.commit("head")
	return r
}

// TestDerivedTimedOut covers REQ-API-005: when derivation runs out of time, it is done with no
// derived change, and names as not derived the directory of every old and new path of the eligible
// files, test-only and renamed-away directories included.
func TestDerivedTimedOut(t *testing.T) {
	t.Parallel()
	var asked []iface.File
	ex := extractFunc(func(_ context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
		asked = req.Files
		return nil, nil, fmt.Errorf("load: %w", context.DeadlineExceeded)
	})
	f := newFixture(t, spreadRepo(t), fixtureOptions{extractors: goOnly(t, ex)})
	f.serveRun()
	d := waitDerived(t, f)
	type notDTO = struct {
		Package string `json:"package"`
		Reason  string `json:"reason"`
	}
	const reason = "derivation did not finish within 2m0s"
	want := []notDTO{{".", reason}, {"p", reason}, {"q", reason}, {"r", reason}}
	if len(d.Rows) != 0 || d.Error != "" || !reflect.DeepEqual(d.NotDerived, want) {
		t.Errorf("derivation = %+v; want done, no rows, not derived %+v (extractor asked about %+v)", d, want, asked)
	}
}

// TestDerivedFailed covers REQ-API-005: an extractor failure fails the derivation with the
// language named in the error.
func TestDerivedFailed(t *testing.T) {
	t.Parallel()
	ex := extractFunc(func(context.Context, iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
		return nil, nil, errors.New("read tree: boom")
	})
	f := newFixture(t, spreadRepo(t), fixtureOptions{extractors: goOnly(t, ex)})
	f.serveRun()
	deadline := time.Now().Add(30 * time.Second)
	d := f.derivation()
	for d.State == "running" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		d = f.derivation()
	}
	if d.State != "failed" || d.Error != "derive go interface changes: read tree: boom" || len(d.Rows) != 0 {
		t.Errorf("derivation = %+v; want failed with the go extractor's error and no rows", d)
	}
	if got := f.statusDerivation(); got != "failed" {
		t.Errorf("status derivation = %q; want failed", got)
	}
}

// TestDerivesTestOnlyChange records that a change to Go test files alone makes rvw derive: the
// server selects files by language, and the extractor decides what a package is.
func TestDerivesTestOnlyChange(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	r.write("p/p_test.go", "package p\n")
	r.commit("base")
	r.write("p/p_test.go", "package p\n\nfunc helper() {}\n")
	r.commit("head")
	ex := extractFunc(func(context.Context, iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
		return nil, nil, nil
	})
	f := newFixture(t, r, fixtureOptions{extractors: goOnly(t, ex)})
	f.serveRun()
	var sess struct {
		Derives bool `json:"derives"`
	}
	resp := f.do(http.MethodGet, "/api/session", "")
	f.mustStatus(resp, http.StatusOK, "session")
	decode(t, resp.body, &sess)
	if !sess.Derives {
		t.Error("session derives = false; want true for a change to p/p_test.go")
	}
}

// TestRefreshStopsDerivation covers REQ-API-005: a refresh to another file list stops the running
// derivation, and the new generation's derivation runs.
func TestRefreshStopsDerivation(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	r.write("a.go", "package m\n")
	r.commit("base")
	r.write("a.go", "package m\n\nfunc F() {}\n")
	asked := make(chan []iface.File, 2)
	stopped := make(chan struct{}, 2)
	ex := extractFunc(func(ctx context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
		asked <- req.Files
		<-ctx.Done()
		stopped <- struct{}{}
		return nil, nil, ctx.Err()
	})
	f := newFixture(t, r, fixtureOptions{src: source.Uncommitted(), extractors: goOnly(t, ex)})
	f.serveRun()
	select {
	case <-asked:
	case <-time.After(30 * time.Second):
		t.Fatal("the first derivation did not start")
	}
	r.write("b.go", "package m\n")
	if out := f.refresh(); out.Unchanged {
		t.Fatal("refresh after adding b.go = unchanged; want a new generation")
	}
	select {
	case <-stopped:
	case <-time.After(30 * time.Second):
		t.Fatal("the refresh did not stop the first derivation")
	}
	select {
	case files := <-asked:
		if paths := filePaths(files); !slices.Equal(paths, []string{"a.go", "b.go"}) {
			t.Errorf("second derivation asked about %q; want a.go and b.go", paths)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the new generation's derivation did not start")
	}
	if d := f.derivation(); d.State != "running" {
		t.Errorf("derivation after refresh = %+v; want running", d)
	}
}

func (f *fixture) statusDerivation() string {
	f.t.Helper()
	resp := f.do(http.MethodGet, "/api/status", "")
	f.mustStatus(resp, http.StatusOK, "status")
	var s struct {
		Derivation string `json:"derivation"`
	}
	decode(f.t, resp.body, &s)
	return s.Derivation
}

func filePaths(files []iface.File) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.NewPath)
	}
	return out
}

func waitDerived(t *testing.T, f *fixture) derivationDTO {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		d := f.derivation()
		if d.State != "running" {
			if d.State != "done" {
				t.Fatalf("derivation = %+v; want done", d)
			}
			return d
		}
		if time.Now().After(deadline) {
			t.Fatal("derivation still running")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
