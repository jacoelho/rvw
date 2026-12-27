package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jacoelho/h"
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
	go read.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/draft", nil))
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
	s.opening(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		if served() {
			t.Error("analysis may start before the session reply is written")
		}
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/session", nil))
	if !served() {
		t.Error("analysis may not start after the session reply")
	}
}
