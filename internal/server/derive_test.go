package server_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/h/htest"
	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
	"github.com/jacoelho/rvw/internal/server"
	"github.com/jacoelho/rvw/internal/source"
)

type extractFunc func(context.Context, iface.Request) (iface.Outcome, error)

func (extractFunc) Candidates(files []iface.File) []string {
	return interfaces.Extractor{}.Candidates(files)
}
func (e extractFunc) Extract(ctx context.Context, req iface.Request) (iface.Outcome, error) {
	return e(ctx, req)
}

type rowDTO struct {
	Kind      string `json:"kind"`
	Index     int    `json:"index"`
	Matches   int    `json:"matches"`
	Different bool   `json:"different"`
	Package   string `json:"package"`
	Subject   string `json:"subject"`
	Scope     string `json:"scope"`
	Name      string `json:"name"`
	Reason    string `json:"reason"`
	Old       *struct {
		File *int   `json:"file"`
		Path string `json:"path"`
	} `json:"old"`
}
type derivationDTO struct {
	State     string   `json:"state"`
	Error     string   `json:"error"`
	Rows      []rowDTO `json:"rows"`
	Next      *int     `json:"next"`
	Total     int      `json:"total"`
	All       int      `json:"all"`
	Breaking  int      `json:"breaking"`
	Agent     int      `json:"agent"`
	Unchecked int      `json:"unchecked"`
}

const reportURL = "/api/interface/derived"

func (f *fixture) page(query string) derivationDTO {
	f.t.Helper()
	resp := f.do(http.MethodGet, reportURL+query, "")
	f.mustStatus(resp, http.StatusOK, "report page")
	if len(resp.body) > 256<<10 {
		f.t.Fatalf("page takes %d bytes", len(resp.body))
	}
	var d derivationDTO
	decode(f.t, resp.body, &d)
	return d
}

func (f *fixture) loadSession() {
	f.t.Helper()
	f.mustStatus(f.do(http.MethodGet, "/api/session", ""), http.StatusOK, "session")
}

func waitDerived(t *testing.T, f *fixture) derivationDTO {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		d := f.page("")
		if d.State != "running" {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatal("derivation still running")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDerivedInterface(t *testing.T) {
	t.Parallel()
	r := gittest.NewRepo(t)
	r.Write("go.mod", "module m\n")
	r.Write("a.go", "package m\n\nfunc F() {}\n")
	r.Write("notes.txt", "x\n")
	r.Commit("base")
	r.Write("a.go", "package m\n\nfunc F(int) {}\n")
	r.Write("notes.txt", "y\n")
	r.Commit("head")
	release := make(chan struct{})
	asked := make(chan []string, 2)
	ex := extractFunc(func(ctx context.Context, req iface.Request) (iface.Outcome, error) {
		asked <- req.Dirs
		select {
		case <-release:
		case <-ctx.Done():
			return iface.Outcome{}, ctx.Err()
		}
		req.Emit("m", []iface.Extracted{
			{Package: "m", Name: "F", Status: iface.Modified, Verdict: iface.VerdictBreaking, Messages: []string{"changed type"},
				Old: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 2, End: 3}}, New: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 2, End: 3}}},
			{Package: "m", Name: "U", Status: iface.Removed, Verdict: iface.VerdictCompatible, Old: &iface.Site{Path: "untouched.go", Lines: source.LineRange{Start: 1, End: 1}},
				OldCause: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 3, End: 3}}, NewCause: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 3, End: 3}}},
			{Package: "m", Verdict: iface.VerdictBreaking, Messages: []string{"unmapped"}},
		})
		return iface.Outcome{Unchecked: []iface.NotDerived{{Scope: iface.ScopeDirectory, Subject: "m/b", Reason: "new: b.go:1: undefined: x"}}}, nil
	})
	f := newFixture(t, r, fixtureOptions{
		extractor: ex,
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
	f.loadSession()
	select {
	case dirs := <-asked:
		if !slices.Equal(dirs, []string{"."}) {
			t.Fatalf("unexpected candidates %q", dirs)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no comparison after session")
	}
	if d := f.page(""); d.State != "running" || len(d.Rows) != 2 || d.Rows[0].Kind != "agent" || f.statusDerivation() != "running" {
		t.Fatalf("pending %+v", d)
	}
	close(release)
	d := waitDerived(t, f)
	if d.State != "partial" || d.Agent != 2 || d.Breaking != 2 || d.All != 4 || d.Unchecked != 1 || len(d.Rows) != 4 {
		t.Fatalf("report %+v", d)
	}
	if a, b, c, last := d.Rows[0], d.Rows[1], d.Rows[2], d.Rows[3]; a.Name != "F" || a.Matches != 1 || a.Old.File == nil || b.Name != "U" || b.Old.File != nil || b.Old.Path != "untouched.go" || c.Kind != "diagnostic" || c.Old != nil || last.Kind != "agent" || last.Index != 1 {
		t.Fatalf("rows %+v", d.Rows)
	}
	if m := f.page("?filter=matches&row=0"); m.Total != 1 || !m.Rows[0].Different || m.Rows[0].Index != 0 {
		t.Fatalf("overlap %+v", m)
	}
	if a := f.page("?filter=agent&limit=1"); a.Next == nil || *a.Next != 1 || a.Rows[0].Matches != 1 {
		t.Fatalf("agent %+v", a)
	}
	if b := f.page("?filter=breaking&package=m&offset=1"); b.Total != 2 || b.All != 4 || b.Rows[0].Kind != "diagnostic" || b.Next != nil {
		t.Fatalf("breaking %+v", b)
	}
	if u := f.page("?filter=unchecked"); u.Total != 1 || u.Rows[0].Subject != "m/b" || u.Rows[0].Scope != "directory" {
		t.Fatalf("unchecked %+v", u)
	}
	for _, q := range []string{"?filter=bogus", "?offset=5", "?offset=-1", "?limit=101", "?filter=matches", "?filter=matches&row=2", "?row=0", "?filter=agent&package=m", "?limit=1&limit=2", "?x=1"} {
		f.mustStatus(f.do(http.MethodGet, reportURL+q, ""), http.StatusBadRequest, q)
	}
	type quoteDTO struct {
		Code []string `json:"code"`
	}
	type rowNumber struct {
		Old int `json:"old"`
		New int `json:"new"`
	}
	type pairDTO struct {
		Old *quoteDTO `json:"old"`
		New *quoteDTO `json:"new"`

		OldCause  *quoteDTO   `json:"old_cause"`
		NewCause  *quoteDTO   `json:"new_cause"`
		CauseRows []rowNumber `json:"cause_rows"`
	}
	resp = f.do(http.MethodGet, "/api/interface/derived/quotes?d=1&d=0", "")
	f.mustStatus(resp, http.StatusOK, "derived quotes")
	var quotes []pairDTO
	decode(t, resp.body, &quotes)
	wantQuotes := []pairDTO{{OldCause: &quoteDTO{Code: []string{"func F() {}"}}, NewCause: &quoteDTO{Code: []string{"func F(int) {}"}}}, {Old: &quoteDTO{Code: []string{"", "func F() {}"}}, New: &quoteDTO{Code: []string{"", "func F(int) {}"}}}}
	wantQuotes[0].CauseRows = []rowNumber{{Old: 3}, {New: 3}}
	if !reflect.DeepEqual(quotes, wantQuotes) {
		t.Errorf("derived quotes = %s; want %s", mustJSON(t, quotes), mustJSON(t, wantQuotes))
	}
	for _, q := range []string{"", "?d=2", "?d=-1", "?d=x"} {
		f.mustStatus(f.do(http.MethodGet, "/api/interface/derived/quotes"+q, ""), http.StatusBadRequest, "derived quotes"+q)
	}
}

func TestDerivedNothingEligible(t *testing.T) {
	for _, name := range []string{"notes.txt", "p/p_test.go", "go.mod", "p/X.GO"} {
		t.Run(name, func(t *testing.T) {
			r := gittest.NewRepo(t)
			r.Write(name, "before\n")
			r.Commit("base")
			r.Write(name, "after\n")
			r.Commit("head")
			f := newFixture(t, r, fixtureOptions{extractor: extractFunc(func(context.Context, iface.Request) (iface.Outcome, error) {
				t.Error("unexpected load")
				return iface.Outcome{}, nil
			})})
			f.serveRun()
			resp := f.do(http.MethodGet, "/api/session", "")
			f.mustStatus(resp, http.StatusOK, "session")
			if strings.Contains(string(resp.body), `"derives"`) || f.page("").State != "none" {
				t.Fatal("scheduled analysis without a candidate")
			}
		})
	}
}

// spreadRepo is a change to a Go file at the root, a test-only Go package p, and a Go file in q
// renamed to a text file in r.
func spreadRepo(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.NewRepo(t)
	r.Write("go.mod", "module m\n")
	r.Write("a.go", "package m\n\nfunc F() {}\n")
	r.Write("p/p_test.go", "package p\n\nfunc helper() {}\n")
	r.Write("q/x.go", "package q\n\n// X is long enough for git to pair the rename.\nfunc X() {}\n")
	r.Write("go.sum", "")
	r.Write("vendor/v/v.go", "package v\n")
	r.Commit("base")
	r.Write("vendor/v/v.go", "package v\n\nfunc V() {}\n")
	r.Write("a.go", "package m\n\nfunc F(int) {}\n")
	r.Write("p/p_test.go", "package p\n\nfunc helper(int) {}\n")
	r.Remove("q/x.go")
	r.Write("r/x.txt", "package q\n\n// X is long enough for git to pair the rename.\nfunc X() {}\n")
	r.Commit("head")
	return r
}

func TestDerivedTimedOut(t *testing.T) {
	ex := extractFunc(func(_ context.Context, req iface.Request) (iface.Outcome, error) {
		req.Emit("m", []iface.Extracted{{Package: "m", Name: "F"}})
		return iface.Outcome{}, fmt.Errorf("load: %w", context.DeadlineExceeded)
	})
	f := newFixture(t, spreadRepo(t), fixtureOptions{extractor: ex})
	f.serveRun()
	f.loadSession()
	d := waitDerived(t, f)
	u := f.page("?filter=unchecked")
	if d.State != "unavailable" || d.All != 0 || len(u.Rows) != 2 || u.Rows[0].Subject != "." || u.Rows[1].Subject != "q" || !strings.Contains(u.Rows[1].Reason, "2m0s") {
		t.Fatalf("timeout %+v %+v", d, u)
	}
}

func TestDerivedFailed(t *testing.T) {
	ex := extractFunc(func(context.Context, iface.Request) (iface.Outcome, error) {
		return iface.Outcome{}, errors.New("read tree: boom")
	})
	f := newFixture(t, spreadRepo(t), fixtureOptions{extractor: ex, seed: `{"interface":[{"name":"entry","new":{"path":"a.go","start":3,"end":3}}]}`})
	f.serveRun()
	f.loadSession()
	if d := waitDerived(t, f); d.State != "failed" || !strings.Contains(d.Error, "read tree: boom") || d.Agent != 1 || f.page("?filter=agent").Rows[0].Index != 0 || f.statusDerivation() != "failed" {
		t.Fatalf("failure %+v", d)
	}
}

func TestRefreshStopsDerivation(t *testing.T) {
	r := gittest.NewRepo(t)
	r.Write("a.go", "package m\n")
	r.Commit("base")
	r.Write("a.go", "package m\nfunc F() {}\n")
	asked := make(chan []string, 5)
	stopped := make(chan struct{})
	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	ex := extractFunc(func(ctx context.Context, req iface.Request) (iface.Outcome, error) {
		asked <- req.Dirs
		if len(req.Dirs) == 1 {
			<-ctx.Done()
			close(stopped)
			<-release
		}
		req.Emit("m", nil)
		return iface.Outcome{}, nil
	})
	f := newFixture(t, r, fixtureOptions{src: source.Uncommitted(), extractor: ex})
	f.serveRun()
	if d := f.page(""); d.State != "running" {
		t.Fatal(d)
	}
	select {
	case <-asked:
		t.Fatal("work before session")
	default:
	}
	f.loadSession()
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("no initial load")
	}
	if !f.refresh().Unchanged {
		t.Fatal("unchanged refresh replaced generation")
	}
	f.loadSession()
	for _, path := range []string{"b/b.go", "c/c.go"} {
		r.Write(path, "package m\n")
		if f.refresh().Unchanged {
			t.Fatal("no replacement")
		}
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("no cancellation")
	}
	select {
	case <-asked:
		t.Fatal("overlapping analysis")
	default:
	}
	close(release)
	released = true
	select {
	case dirs := <-asked:
		if !slices.Equal(dirs, []string{".", "b", "c"}) {
			t.Fatalf("ran stale generation %q", dirs)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("latest analysis never started")
	}
	if d := waitDerived(t, f); d.State != "complete" || d.All != 0 {
		t.Fatalf("empty successful comparison %+v", d)
	}
	for _, path := range []string{reportURL, reportURL + "/quotes?d=0"} {
		f.mustStatus(f.do(http.MethodGet, path, "", withHeader("Rvw-Generation", "1")), http.StatusConflict, path)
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

func TestManyUncheckedDirectories(t *testing.T) {
	r := spreadRepo(t)
	ex := extractFunc(func(context.Context, iface.Request) (iface.Outcome, error) {
		var out iface.Outcome
		for i := range 1000 {
			out.Unchecked = append(out.Unchecked, iface.NotDerived{Scope: iface.ScopeDirectory, Subject: fmt.Sprintf("p%d", i), Reason: "new: " + strings.Repeat("\x01", 1000)})
		}
		return out, nil
	})
	f := newFixture(t, r, fixtureOptions{extractor: ex})
	f.serveRun()
	f.loadSession()
	if d := waitDerived(t, f); d.State != "unavailable" || d.Unchecked != 1000 {
		t.Fatal("unexpected unchecked count", d)
	}
	seen := 0
	for seen < 1000 {
		d := f.page(fmt.Sprintf("?filter=unchecked&offset=%d", seen))
		if len(d.Rows) == 0 || len(d.Rows) > 100 {
			t.Fatalf("invalid page of %d", len(d.Rows))
		}
		for _, item := range d.Rows {
			if item.Index != seen || item.Subject != fmt.Sprintf("p%d", seen) {
				t.Fatalf("bad index %d at %d", item.Index, seen)
			}
			seen++
		}
		if (d.Next == nil) != (seen == 1000) || d.Next != nil && *d.Next != seen {
			t.Fatalf("invalid cursor after %d", seen)
		}
	}
}

// writeHook is a reply whose body goes to write.
type writeHook struct {
	http.ResponseWriter
	write func([]byte) (int, error)
}

func (w writeHook) Write(b []byte) (int, error) { return w.write(b) }

// sendHooked serves one request in process and gives the reply's body to write.
func (f *fixture) sendHooked(method, path string, write func([]byte) (int, error)) *htest.Response {
	f.t.Helper()
	req := httptest.NewRequestWithContext(f.t.Context(), method, "http://"+f.addr+path, nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Rvw-Generation", fmt.Sprint(f.gen))
	handler := f.srv.HandlerForTest(f.addr)
	return htest.ForHandler(f.t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(writeHook{w, write}, r)
	})).Send(req)
}

func TestSessionWriteFailureStillStartsAnalysis(t *testing.T) {
	ex := extractFunc(func(_ context.Context, req iface.Request) (iface.Outcome, error) {
		req.Emit("m", nil)
		return iface.Outcome{}, nil
	})
	f := newFixture(t, spreadRepo(t), fixtureOptions{extractor: ex})
	f.serveRun()
	f.page("")
	r := f.sendHooked(http.MethodGet, "/api/session", func([]byte) (int, error) { return 0, io.ErrClosedPipe })
	if !r.Aborted || waitDerived(t, f).State != "complete" {
		t.Fatal("analysis depends on a successful session write")
	}
}

func TestAbandonDoesNotWaitForAnalysis(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	ex := extractFunc(func(ctx context.Context, _ iface.Request) (iface.Outcome, error) {
		close(started)
		<-ctx.Done()
		<-release
		return iface.Outcome{}, ctx.Err()
	})
	f := newFixture(t, spreadRepo(t), fixtureOptions{extractor: ex})
	f.serveRun()
	f.loadSession()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("analysis did not start")
	}
	done := make(chan server.Outcome, 1)
	go func() { done <- f.srv.Abandon() }()
	select {
	case got := <-done:
		if got != server.Interrupted {
			t.Errorf("abandon returned %v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("abandon waited for analysis cleanup")
	}
}

func TestReportWireBudget(t *testing.T) {
	r := gittest.NewRepo(t)
	lines := "package p\n" + strings.Repeat("// unchanged\n", 20)
	r.Write("p.go", lines+"var V = 0\n")
	r.Commit("base")
	r.Write("p.go", lines+"var V = 1\n")
	r.Commit("head")
	ex := extractFunc(func(_ context.Context, req iface.Request) (iface.Outcome, error) {
		site := &iface.Site{Path: "p.go", Lines: source.LineRange{Start: 1, End: 20}}
		rows := make([]iface.Extracted, 100)
		for i := range rows {
			rows[i] = iface.Extracted{Package: "p", Name: fmt.Sprintf("N%d", i), Status: iface.Modified, Verdict: iface.VerdictBreaking,
				Old: site, New: site, OldCause: site, NewCause: site, Messages: []string{strings.Repeat("\x01", 400)}}
		}
		req.Emit("p", rows)
		return iface.Outcome{Scope: strings.Repeat("\x01", 500)}, nil
	})
	f := newFixture(t, r, fixtureOptions{extractor: ex})
	f.serveRun()
	f.loadSession()
	first := waitDerived(t, f)
	if first.Total != 100 || first.Next == nil || len(first.Rows) == 0 {
		t.Fatal("the report was not split into pages")
	}
	last := f.page(fmt.Sprintf("?offset=%d", *first.Next))
	if last.Next != nil || len(last.Rows)+len(first.Rows) != 100 {
		t.Fatal("lost findings across page boundary")
	}
}
