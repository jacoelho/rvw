package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
)

func smallRepo(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.NewRepo(t)
	r.Write("a.txt", numberedLines("line", 5))
	r.Commit("base")
	r.Write("a.txt", strings.Replace(numberedLines("line", 5), "line 3\n", "line three\n", 1))
	r.Commit("head")
	return r
}

// TestSecurityMatrix covers local request protection (token, Host and cross-origin checks):
// each request breaks exactly one rule, is rejected without being cached, and has no effect on the draft. The finish
// cases make the delivery count meaningful, the cancel cases the open session.
func TestSecurityMatrix(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	summary := `{"summary":"changed"}`

	type matrixCase struct {
		name   string
		method string
		path   string
		body   string
		opts   []reqOption
		want   int
	}
	cases := []matrixCase{
		{"API without token", http.MethodGet, "/api/session", "", []reqOption{withoutToken()}, http.StatusUnauthorized},
		{"API with wrong token", http.MethodGet, "/api/session", "", []reqOption{withToken("wrong")}, http.StatusUnauthorized},
		{"API with token as query", http.MethodGet, "/api/session?token=" + f.token, "", []reqOption{withoutToken()}, http.StatusUnauthorized},
		{"write without token", http.MethodPut, "/api/summary", summary, []reqOption{withoutToken()}, http.StatusUnauthorized},
		{"search without token", http.MethodGet, "/api/search?q=line", "", []reqOption{withoutToken()}, http.StatusUnauthorized},
		{"search with token as query", http.MethodGet, "/api/search?q=line&token=" + f.token, "", []reqOption{withoutToken()}, http.StatusUnauthorized},
		{"API with foreign Host", http.MethodGet, "/api/session", "", []reqOption{withForeignHost()}, http.StatusMisdirectedRequest},
		{"root with foreign Host", http.MethodGet, "/", "", []reqOption{withForeignHost()}, http.StatusMisdirectedRequest},
		{"root without token", http.MethodGet, "/", "", []reqOption{withoutToken()}, http.StatusUnauthorized},
		{"root with token", http.MethodGet, "/", "", nil, http.StatusNotFound},
		{"write with foreign Host", http.MethodPut, "/api/summary", summary, []reqOption{withForeignHost()}, http.StatusMisdirectedRequest},
		{"unknown member", http.MethodPut, "/api/summary", `{"summary":"changed","extra":1}`, nil, http.StatusBadRequest},
		{"duplicate member", http.MethodPut, "/api/summary", `{"summary":"a","summary":"changed"}`, nil, http.StatusBadRequest},
		{"trailing data", http.MethodPut, "/api/summary", `{"summary":"changed"} {}`, nil, http.StatusBadRequest},
		{"not JSON content type", http.MethodPut, "/api/summary", summary, []reqOption{withContentType("text/plain")}, http.StatusUnsupportedMediaType},
		// The body is valid JSON cut at the limit inside a string, so only its size is wrong.
		{"body over 1 MiB", http.MethodPut, "/api/summary", `{"summary":"` + strings.Repeat("x", 1<<20) + `"}`, nil, http.StatusRequestEntityTooLarge},
	}
	writes := []struct{ name, method, path, body string }{
		{"summary", http.MethodPut, "/api/summary", summary},
		{"cancel", http.MethodPost, "/api/cancel", ""},
		{"finish", http.MethodPost, "/api/finish", ""},
	}
	for _, w := range writes {
		for _, c := range []struct {
			name string
			opts []reqOption
		}{
			// The default same-origin Origin stays, so Sec-Fetch-Site alone refuses these.
			{"cross-site Sec-Fetch-Site", []reqOption{withSecFetchSite("cross-site")}},
			{"same-site Sec-Fetch-Site", []reqOption{withSecFetchSite("same-site")}},
			{"foreign Origin", []reqOption{withOrigin("http://evil.example")}},
			{"foreign Origin on another loopback port", []reqOption{withOrigin("http://localhost:1")}},
			{"null Origin", []reqOption{withOrigin("null")}},
		} {
			cases = append(cases, matrixCase{w.name + " with " + c.name, w.method, w.path, w.body, c.opts, http.StatusForbidden})
		}
	}
	for _, c := range cases {
		r := f.do(c.method, c.path, c.body, c.opts...)
		if r.status != c.want {
			t.Errorf("%s: status %d, want %d; body %q", c.name, r.status, c.want, r.body)
		}
		if got := r.header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", c.name, got)
		}
	}

	s := f.session()
	if s.Summary != "" {
		t.Errorf("rejected requests changed the draft: summary %q", s.Summary)
	}
	r := f.do(http.MethodGet, "/api/session", "")
	if r.status != http.StatusOK {
		t.Errorf("session still open after rejected cancel: status %d", r.status)
	}
	if got := r.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("accepted request: Cache-Control %q, want no-store", got)
	}
	if n := f.delivered.count(); n != 0 {
		t.Errorf("rejected requests delivered %d results", n)
	}
}

// TestCrossOriginAccepted: a state-changing request with the token is accepted unless its
// Sec-Fetch-Site marks it cross-site or, without Sec-Fetch-Site, its Origin's host differs from
// the listener's. Sec-Fetch-Site takes precedence over Origin, and Origin's scheme is not compared.
func TestCrossOriginAccepted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		opts func(addr string) []reqOption
	}{
		{"neither header", func(string) []reqOption { return []reqOption{withOrigin("")} }},
		{"Sec-Fetch-Site none without Origin", func(string) []reqOption {
			return []reqOption{withOrigin(""), withSecFetchSite("none")}
		}},
		{"Sec-Fetch-Site none with a foreign Origin", func(string) []reqOption {
			return []reqOption{withOrigin("http://evil.example"), withSecFetchSite("none")}
		}},
		{"Sec-Fetch-Site same-origin with a foreign Origin", func(string) []reqOption {
			return []reqOption{withOrigin("http://evil.example"), withSecFetchSite("same-origin")}
		}},
		{"Origin of another scheme on the listener's host", func(addr string) []reqOption {
			return []reqOption{withOrigin("https://" + addr)}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, smallRepo(t), fixtureOptions{})
			f.serveHandler()
			r := f.do(http.MethodPut, "/api/summary", `{"summary":"accepted"}`, c.opts(f.addr)...)
			if r.status < 200 || r.status > 299 {
				t.Errorf("status %d, want 2xx", r.status)
			}
			if s := f.session(); s.Summary != "accepted" {
				t.Errorf("summary %q, want the accepted write", s.Summary)
			}
		})
	}
}
