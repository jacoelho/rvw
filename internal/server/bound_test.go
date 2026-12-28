package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/h"
	"github.com/jacoelho/h/htest"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
)

func TestRefreshWaitsForBoundRequest(t *testing.T) {
	var s Server
	s.gen.Store(&generation{id: 1})
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s.cfg.Refresh = func(context.Context) (review.Refreshed, error) {
		select {
		case <-release:
		default:
			t.Error("snapshot replaced during bound read")
		}
		return review.Refreshed{}, review.ErrEnded
	}
	read := s.unrefreshed(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(entered)
		<-release
	}))
	go htest.ForHandler(t, read).Do(http.MethodGet, "/api/draft", nil)
	<-entered
	post := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/refresh", nil)
	post.Header.Set(reviewapi.GenerationHeader, "1")
	var refused error
	go func() {
		defer close(done)
		_, refused = s.postRefresh(t.Context(), h.NewRequest(post, h.Empty{}))
	}()
	deadline := time.After(5 * time.Second)
	for s.refreshMu.TryRLock() {
		s.refreshMu.RUnlock()
		select {
		case <-done:
			close(release)
			t.Fatal("refresh returned before the bound handler")
		case <-deadline:
			close(release)
			t.Fatal("refresh did not wait for the read")
		case <-time.After(time.Millisecond):
		}
	}
	close(release)
	select {
	case <-done:
	case <-deadline:
		t.Fatal("refresh did not proceed")
	}
	if !errors.Is(refused, review.ErrEnded) {
		t.Fatal(refused)
	}
}

func TestAnalysisWaitsForTheSessionReply(t *testing.T) {
	s := Server{facts: &factRuns{}}
	served := func() bool {
		s.facts.mu.Lock()
		defer s.facts.mu.Unlock()
		return s.facts.served
	}
	htest.ForHandler(t, s.opening(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		if served() {
			t.Error("analysis may start before the session reply is written")
		}
	}))).Do(http.MethodGet, "/api/session", nil)
	if !served() {
		t.Error("analysis may not start after the session reply")
	}
}

func TestPanicIsLoggedWithItsStack(t *testing.T) {
	var log strings.Builder
	s := Server{log: slog.New(slog.NewTextHandler(&log, nil))}
	router, err := h.New(h.Config{OnError: s.logFailure})
	if err != nil {
		t.Fatal(err)
	}
	router.Get("/api/file", func(context.Context, h.Request[h.Empty]) (h.Response[h.Empty], error) { panic("boom") })
	htest.New(t, router).Do(http.MethodGet, "/api/file", nil).Expect(t, http.StatusInternalServerError)
	for _, want := range []string{"boom", "path=/api/file", "TestPanicIsLoggedWithItsStack"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log lacks %q:\n%s", want, log.String())
		}
	}
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.deadline = t
	return nil
}

func TestTheReplyThatEndsTheSessionIsBounded(t *testing.T) {
	s := Server{ended: make(chan Outcome, 1)}
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	s.ending(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		decide(r.Context(), Finished)
	})).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/finish", nil))
	if left := time.Until(w.deadline); left <= 0 || left > 30*time.Second {
		t.Errorf("the reply may take %v; want at most 30s", left)
	}
	select {
	case o := <-s.ended:
		if o != Finished {
			t.Errorf("the session ended with %v, want finished", o)
		}
	default:
		t.Error("the session did not end")
	}
}
