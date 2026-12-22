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
	pages := make(chan string, 2)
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
		pages <- r.Header.Get(reviewapi.PageHeader)
		write(t, w, `{"version":3,"order":[1,0],"rows":[]}`)
	})
	for range 2 {
		a, err := c.At(7).Arrangement(t.Context(), reviewapi.OrderTree, "a b&c")
		if err != nil || a.Version != 3 || len(a.Order) != 2 {
			t.Errorf("Arrangement = %+v, %v", a, err)
		}
	}
	if first, second := <-pages, <-pages; first == "" || first != second {
		t.Errorf("page ids %q and %q; want one id", first, second)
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
		if _, err := client.At(7).File(t.Context(), 0); !errors.Is(err, c.want) {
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
	if _, err := c.Status(t.Context(), 0); err == nil {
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
