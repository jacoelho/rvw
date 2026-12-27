package server_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/server"
)

// The patterns, sh case patterns over " $* ", of the commands a gittest.Gate holds. patchCommands
// has a standalone -p; searchCommands has --column, which startup's generated-file grep never
// passes.
const (
	patchCommands  = `*" -p "*`
	searchCommands = `*" --column "*`
)

// TestSessionEndCancelsRequests covers plan item F: when the session ends, requests still running
// git are cancelled, so Run shuts down without waiting for them and their git processes are gone,
// and the request that ended the session is still answered.
func TestSessionEndCancelsRequests(t *testing.T) {
	ends := []struct {
		end  func(f *fixture, stop context.CancelFunc)
		name string
		want server.Outcome
	}{
		{name: "cancel", want: server.Cancelled, end: func(f *fixture, _ context.CancelFunc) {
			f.mustStatus(f.do(http.MethodPost, "/api/cancel", ""), http.StatusNoContent, "cancel")
		}},
		{name: "signal", want: server.Interrupted, end: func(_ *fixture, stop context.CancelFunc) { stop() }},
	}
	requests := []struct{ name, path, gated string }{
		{"file", "/api/file?i=0", patchCommands},
		{"search", "/api/search?q=line", searchCommands},
	}
	for _, tc := range ends {
		for _, req := range requests {
			t.Run(tc.name+"/"+req.name, func(t *testing.T) {
				g := gittest.NewGate(t, req.gated)
				f := newFixture(t, smallRepo(t), fixtureOptions{})
				done, stop := f.serveRun()
				g.Hold()
				go func() { _, _ = f.send(http.MethodGet, req.path, "") }()
				g.WaitHeld(1)

				tc.end(f, stop)
				// Without cancellation, Shutdown waits for the held request until its deadline and
				// Run reports that it could not shut down.
				res := waitRun(t, done)
				if res.outcome != tc.want || res.err != nil {
					t.Errorf("Run = %v, %v; want %v, nil", res.outcome, res.err, tc.want)
				}
				gittest.RequireGone(t, g.Log, 10*time.Second)
			})
		}
	}
}

// TestCommentValidationTakesAFileSlot covers plan item E: validating a line comment reads the
// file's diff, so it waits for a file slot like a file view; a review comment and an edit need
// none, and the session stays responsive meanwhile. It relies on the server's two file slots.
func TestCommentValidationTakesAFileSlot(t *testing.T) {
	g := gittest.NewGate(t, patchCommands)
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	_, _ = f.serveRun()
	g.Hold()
	for range 2 {
		go func() { _, _ = f.send(http.MethodGet, "/api/file?i=0", "") }()
	}
	g.WaitHeld(2)

	f.mustStatus(f.createComment("r1", targetDTO{Target: "review"}, "x"), http.StatusOK, "a review comment while both slots are held")
	f.mustStatus(f.editComment("r1", "x, edited"), http.StatusOK, "an edit while both slots are held")

	put := make(chan response, 1)
	go func() {
		r, err := f.send(http.MethodPut, "/api/comments/l1", putCommentBody(t, placementDTO{Target: "line", File: new(0), Side: "new", Line: 3}, "y"), createOnly)
		if err != nil {
			r.status = -1
		}
		put <- r
	}()
	time.Sleep(500 * time.Millisecond)
	if n := g.Held(); n != 2 {
		t.Fatalf("%d patch commands ran while both file slots were held; want 2", n)
	}
	g.Release()
	select {
	case r := <-put:
		f.mustStatus(r, http.StatusOK, "the line comment after the slots were freed")
	case <-time.After(10 * time.Second):
		t.Fatal("the line comment did not complete after the slots were freed")
	}
	ids := commentIDs(f.session().Comments)
	if strings.Join(ids, ",") != "l1,r1" && strings.Join(ids, ",") != "r1,l1" {
		t.Errorf("session comments %v; want l1 and r1", ids)
	}
}

// TestSlotWaitEndsWithAReply: a request waiting for a file slot when the session ends is answered
// 503 with a reason, not an empty 200, and never runs git. Each handler that runs git waits for a
// slot. It relies on the server's two file slots.
func TestSlotWaitEndsWithAReply(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		opts                     []reqOption
	}{
		{name: "file", method: http.MethodGet, path: "/api/file?i=0"},
		{name: "context", method: http.MethodGet, path: "/api/file/context?i=0&from=1&to=1"},
		{name: "line comment", method: http.MethodPut, path: "/api/comments/l1",
			body: `{"target":{"target":"line","file":0,"side":"new","line":3},"body":"y"}`, opts: []reqOption{createOnly}},
		{name: "result", method: http.MethodGet, path: "/api/result.md"},
		{name: "search", method: http.MethodGet, path: "/api/search?q=line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gittest.NewGate(t, patchCommands)
			// Any search that ran would reach this gate and be logged.
			searches := gittest.NewGate(t, searchCommands)
			f := newFixture(t, smallRepo(t), fixtureOptions{})
			done, stop := f.serveRun()
			g.Hold()
			searches.Hold()
			for range 2 {
				go func() { _, _ = f.send(http.MethodGet, "/api/file?i=0", "") }()
			}
			g.WaitHeld(2)

			type reply struct {
				r   response
				err error
			}
			third := make(chan reply, 1)
			go func() {
				r, err := f.send(tc.method, tc.path, tc.body, tc.opts...)
				third <- reply{r, err}
			}()
			// Long enough for the third request to reach the slot wait.
			time.Sleep(300 * time.Millisecond)
			stop()
			var got reply
			select {
			case got = <-third:
			case <-time.After(10 * time.Second):
				t.Fatal("the request waiting for a slot was not answered after the session ended")
			}
			if got.err != nil {
				t.Fatalf("the request waiting for a slot got a connection error, not a reply: %v", got.err)
			}
			if n := g.Held(); n != 2 {
				t.Errorf("%d patch commands ran; want the 2 that held the slots", n)
			}
			if n := searches.Held(); n != 0 {
				t.Errorf("%d searches ran; want none", n)
			}
			if got.r.status != http.StatusServiceUnavailable || strings.TrimSpace(string(got.r.body)) == "" {
				t.Errorf("status %d, body %q; want 503 with a reason", got.r.status, got.r.body)
			}
			if res := waitRun(t, done); res.err != nil {
				t.Errorf("Run: %v", res.err)
			}
		})
	}
}

// TestInvalidSideIsRefused: a line or range comment whose side is neither old nor new is refused
// with 422 and a reason naming the sides, and nothing is stored.
func TestInvalidSideIsRefused(t *testing.T) {
	t.Parallel()
	repo := gittest.NewRepo(t)
	repo.Write("a.txt", numberedLines("line", 5))
	repo.Commit("base")
	repo.Write("a.txt", strings.Replace(numberedLines("line", 5), "line 3\n", "line three\n", 1))
	repo.Commit("head")
	f := newFixture(t, repo, fixtureOptions{})
	f.serveHandler()
	a := f.session().fileIndex(t, "a.txt")
	for _, side := range []string{"x", ""} {
		for kind, target := range map[string]map[string]any{
			"line":  {"target": "line", "file": a, "side": side, "line": 1},
			"range": {"target": "range", "file": a, "side": side, "start": 1, "end": 2},
		} {
			body := mustJSON(t, map[string]any{"target": target, "body": "b"})
			r := f.do(http.MethodPut, "/api/comments/c", body, createOnly)
			if r.status != http.StatusUnprocessableEntity {
				t.Errorf("%s, side %q: status %d, want 422; body %q", kind, side, r.status, r.body)
				continue
			}
			if reason := string(r.body); !strings.Contains(reason, `"old"`) || !strings.Contains(reason, `"new"`) {
				t.Errorf("%s, side %q: reason %q does not name the sides", kind, side, reason)
			}
		}
	}
	if cs := f.session().Comments; len(cs) != 0 {
		t.Errorf("refused creates stored %d comments", len(cs))
	}
}
