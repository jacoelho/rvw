package reviewclient_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
)

const token = "SECRETTOKEN"

func newClient(t *testing.T, handler http.HandlerFunc) *reviewclient.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	c, err := reviewclient.New(ts.URL + "/#token=" + token)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func write(t *testing.T, w io.Writer, text string) {
	t.Helper()
	if _, err := io.WriteString(w, text); err != nil {
		t.Error(err)
	}
}

func TestNewRefusesOtherURLsWithoutShowingThem(t *testing.T) {
	t.Parallel()
	for name, url := range map[string]string{
		"another host":     "http://192.0.2.1:80/#token=" + token,
		"a host name":      "http://localhost:80/#token=" + token,
		"https":            "https://127.0.0.1:80/#token=" + token,
		"no port":          "http://127.0.0.1/#token=" + token,
		"no token":         "http://127.0.0.1:80/" + token,
		"an empty token":   "http://127.0.0.1:80/" + token + "#token=",
		"a malformed text": "http://127.0.0.1:80/%zz#token=" + token,
	} {
		_, err := reviewclient.New(url)
		if err == nil {
			t.Errorf("New accepted %s", name)
		} else if strings.Contains(err.Error(), token) {
			t.Errorf("the error for %s shows the token: %v", name, err)
		}
	}
}

func TestRequestsIdentifyTheClient(t *testing.T) {
	t.Parallel()
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get(reviewapi.GenerationHeader); got != "7" {
			t.Errorf("generation = %q, want 7", got)
		}
		if got := r.URL.String(); got != "/api/arrangement?filter=a+b%26c&order=tree" {
			t.Errorf("request to %s", got)
		}
		write(t, w, `{"version":3,"order":[1,0],"rows":[]}`)
	})
	a, err := c.At(7).Arrangement(t.Context(), reviewapi.OrderTree, "a b&c")
	if err != nil || a.Version != 3 || len(a.Order) != 2 {
		t.Errorf("Arrangement = %+v, %v", a, err)
	}
}

func TestCommentRequests(t *testing.T) {
	t.Parallel()
	var got []string
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got = append(got, strings.Join([]string{r.Method, r.URL.Path, r.Header.Get("If-Match"), r.Header.Get("If-None-Match"), string(body)}, " "))
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		write(t, w, `{"id":"a","version":4,"author":"human","body":"x","target":{"target":"file"},"order":[0,0,0,0]}`)
	})
	file, line := 2, 17
	g := c.At(7)
	created, err := g.CreateComment(t.Context(), "a", reviewapi.Placement{File: &file, Kind: reviewapi.TargetLine, Side: reviewapi.New, Line: &line}, "x")
	if err != nil || created.Version != 4 {
		t.Errorf("CreateComment = %+v, %v", created, err)
	}
	if _, err := g.UpdateComment(t.Context(), "a", 4, "y"); err != nil {
		t.Error(err)
	}
	if err := g.DeleteComment(t.Context(), "a", 5); err != nil {
		t.Error(err)
	}
	want := []string{
		`PUT /api/comments/a  * {"target":{"file":2,"line":17,"target":"line","side":"new"},"body":"x"}`,
		`PUT /api/comments/a "4"  {"body":"y"}`,
		`DELETE /api/comments/a "5"  `,
	}
	if !slices.Equal(got, want) {
		t.Errorf("requests\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFinishRequests(t *testing.T) {
	t.Parallel()
	var got []string
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got = append(got, strings.Join([]string{r.Method, r.URL.Path, r.Header.Get(reviewapi.GenerationHeader), string(body)}, " "))
		switch r.URL.Path {
		case "/api/result.md":
			write(t, w, "# Review\r\n\xff")
		case "/api/finish":
			write(t, w, `{"delivered":false,"markdown":"# Review","error":"broken pipe"}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	g := c.At(7)
	if err := g.SetSummary(t.Context(), "ok"); err != nil {
		t.Error(err)
	}
	if err := g.DeleteComments(t.Context(), []reviewapi.CommentVersion{{ID: "a", Version: 4}}); err != nil {
		t.Error(err)
	}
	if text, err := g.Result(t.Context()); err != nil || text != "# Review\r\n\xff" {
		t.Errorf("Result = %q, %v; want the bytes of the reply", text, err)
	}
	want := reviewapi.Delivery{Markdown: "# Review", Error: "broken pipe"}
	if d, err := g.Finish(t.Context()); err != nil || d != want {
		t.Errorf("Finish = %+v, %v; want %+v", d, err, want)
	}
	if err := c.Cancel(t.Context()); err != nil {
		t.Error(err)
	}
	requests := []string{
		`PUT /api/summary 7 {"summary":"ok"}`,
		`POST /api/comments/delete 7 {"comments":[{"id":"a","version":4}]}`,
		"GET /api/result.md 7 ", "POST /api/finish 7 ", "POST /api/cancel  ",
	}
	if !slices.Equal(got, requests) {
		t.Errorf("requests %q, want %q", got, requests)
	}
}

func TestReadRequests(t *testing.T) {
	t.Parallel()
	var got []string
	reply := "{}"
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.String()+" "+r.Header.Get(reviewapi.GenerationHeader))
		write(t, w, reply)
	})
	g, row := c.At(7), 0
	for _, read := range []func() error{
		func() error { _, err := c.Status(t.Context(), reviewclient.StatusQuery{}); return err },
		func() error {
			_, err := c.Status(t.Context(), reviewclient.StatusQuery{Counts: 4, HasWhitespace: true, Check: true})
			return err
		},
		func() error {
			_, err := g.File(t.Context(), reviewclient.FileQuery{File: 2, Scope: reviewapi.ScopeAll})
			return err
		},
		func() error {
			_, err := g.File(t.Context(), reviewclient.FileQuery{File: 2, Scope: reviewapi.ScopeSince, MarkWhitespace: true})
			return err
		},
		func() error { _, err := g.Context(t.Context(), 2, reviewapi.ScopeAll, 5, 54); return err },
		func() error { _, err := g.Symbols(t.Context(), 2, reviewapi.ScopeAll); return err },
		func() error { _, err := g.Definitions(t.Context(), 2, reviewapi.Old, 9); return err },
		func() error { _, err := g.Code(t.Context(), reviewapi.New, "a b/c.go"); return err },
		func() error { _, err := g.Files(t.Context(), "a b", reviewapi.OrderTree); return err },
		func() error { _, err := g.Search(t.Context(), "x&y"); return err },
		func() error { _, err := g.Report(t.Context(), reviewclient.ReportQuery{}); return err },
		func() error {
			_, err := g.Report(t.Context(), reviewclient.ReportQuery{Filter: reviewapi.FilterMatches, Package: "p", Row: &row, Offset: 40, Limit: 10})
			return err
		},
	} {
		if err := read(); err != nil {
			t.Error(err)
		}
	}
	reply = `[{"new":{"code":["a"]}}]`
	for _, quote := range []func(context.Context, int) (reviewapi.InterfaceQuote, error){g.InterfaceQuote, g.DerivedQuote} {
		if q, err := quote(t.Context(), 3); err != nil || q.New == nil || q.New.Code[0] != "a" {
			t.Errorf("quote = %+v, %v", q, err)
		}
	}
	want := []string{
		"GET /api/status?since=0 ",
		"GET /api/status?check=1&since=4&ws_known=1 ",
		"GET /api/file?i=2&scope=all 7",
		"GET /api/file?i=2&scope=since&ws=1 7",
		"GET /api/file/context?from=5&i=2&scope=all&to=54 7",
		"GET /api/file/symbols?i=2&scope=all 7",
		"GET /api/file/definitions?i=2&line=9&side=old 7",
		"GET /api/code?path=a+b%2Fc.go&side=new 7",
		"GET /api/files?order=tree&q=a+b 7",
		"GET /api/search?q=x%26y 7",
		"GET /api/interface/derived 7",
		"GET /api/interface/derived?filter=matches&limit=10&offset=40&package=p&row=0 7",
		"GET /api/interface/quotes?i=3 7",
		"GET /api/interface/derived/quotes?d=3 7",
	}
	if !slices.Equal(got, want) {
		t.Errorf("requests\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	reply = "[]"
	if _, err := g.DerivedQuote(t.Context(), 3); err == nil {
		t.Error("DerivedQuote accepted a reply without a quote")
	}
}

func TestReviewStateRequests(t *testing.T) {
	t.Parallel()
	var got []string
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got = append(got, strings.Join([]string{r.Method, r.URL.EscapedPath(), r.Header.Get(reviewapi.GenerationHeader), string(body)}, " "))
		switch r.URL.Path {
		case "/api/earlier/a/b/copy":
			write(t, w, `{"id":"new","copied_from":"a/b"}`)
		case "/api/refresh":
			write(t, w, `{"generation":8,"moved":[{"id":"c"}]}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	g := c.At(7)
	if err := g.SetViewed(t.Context(), []int{3, 1}, true); err != nil {
		t.Error(err)
	}
	if err := g.SetHideWhitespace(t.Context(), false); err != nil {
		t.Error(err)
	}
	if copied, err := g.CopyEarlier(t.Context(), "a/b", "new"); err != nil || copied.CopiedFrom != "a/b" {
		t.Errorf("CopyEarlier = %+v, %v", copied, err)
	}
	if r, err := g.Refresh(t.Context()); err != nil || r.Generation != 8 || len(r.Moved) != 1 {
		t.Errorf("Refresh = %+v, %v", r, err)
	}
	want := []string{
		`PUT /api/viewed 7 {"files":[3,1],"viewed":true}`,
		`PUT /api/hide-whitespace 7 {"hide":false}`,
		`POST /api/earlier/a%2Fb/copy 7 {"id":"new"}`,
		"POST /api/refresh 7 ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("requests\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestReplyErrors(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		want       error
		generation string
		status     int
	}{
		"another generation": {want: reviewclient.ErrSuperseded, generation: "8", status: http.StatusConflict},
		"stale comment":      {want: reviewclient.ErrStaleEdit, status: http.StatusPreconditionFailed},
		"ended":              {want: reviewclient.ErrEnded, status: http.StatusGone},
	} {
		client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
			if c.generation != "" {
				w.Header().Set(reviewapi.GenerationHeader, c.generation)
			}
			w.WriteHeader(c.status)
		})
		if _, err := client.At(7).File(t.Context(), reviewclient.FileQuery{Scope: reviewapi.ScopeAll}); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}

	client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "a finish is running", http.StatusConflict)
	})
	_, err := client.Session(t.Context())
	refused, ok := errors.AsType[*reviewclient.RefusedError](err)
	if !ok || refused.Status != http.StatusConflict || refused.Reason != "a finish is running" {
		t.Errorf("a conflict without a generation = %v, want its reason", err)
	}
}

func TestUnknownMemberIsAnError(t *testing.T) {
	t.Parallel()
	c := newClient(t, func(w http.ResponseWriter, _ *http.Request) { write(t, w, `{"generation":1,"surprise":true}`) })
	if _, err := c.Status(t.Context(), reviewclient.StatusQuery{}); err == nil {
		t.Error("Status accepted a member that it does not know")
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/session" {
			t.Errorf("the client followed a redirect to %s", r.URL)
		}
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	if _, err := c.Session(t.Context()); err == nil {
		t.Error("a redirect gave no error")
	}
}

func TestHoldConnectsAgainUntilTheReviewEnds(t *testing.T) {
	t.Parallel()
	connections := 0
	c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		connections++
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		if connections < 3 {
			panic(http.ErrAbortHandler)
		}
	})
	if err := c.Hold(t.Context()); !errors.Is(err, reviewclient.ErrEnded) {
		t.Errorf("Hold = %v, want ErrEnded", err)
	}
	if connections != 3 {
		t.Errorf("%d connections, want 3", connections)
	}
}

func TestHoldEndsWhenNothingAnswers(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.NotFoundHandler())
	c, err := reviewclient.New(ts.URL + "/#token=" + token)
	if err != nil {
		t.Fatal(err)
	}
	ts.Close()
	if err := c.Hold(t.Context()); err == nil || errors.Is(err, reviewclient.ErrEnded) || errors.Is(err, context.Canceled) {
		t.Errorf("Hold = %v, want the refused connection", err)
	}
}
