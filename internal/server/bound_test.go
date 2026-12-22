package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
	read := s.bound(func(http.ResponseWriter, *http.Request, *generation) { close(entered); <-release })
	get := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/interface/derived/quotes?d=0", nil)
	get.Header.Set(reviewapi.GenerationHeader, "1")
	go read(httptest.NewRecorder(), get)
	<-entered
	post := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/refresh", nil)
	post.Header.Set(reviewapi.GenerationHeader, "1")
	reply := httptest.NewRecorder()
	go func() {
		defer close(done)
		s.postRefresh(reply, post)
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
	if reply.Code != http.StatusGone {
		t.Fatal(reply.Code)
	}
}
