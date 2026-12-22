package server_test

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/server"
)

// hold opens a presence connection for page and returns it once the server counts it.
func (f *fixture) hold(page string) net.Conn {
	f.t.Helper()
	conn, err := (&net.Dialer{}).DialContext(f.t.Context(), "tcp", f.addr)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			f.t.Error(err)
		}
	})
	req, err := http.NewRequestWithContext(f.t.Context(), http.MethodGet, "http://"+f.addr+"/api/presence", http.NoBody)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Rvw-Page", page)
	if err := req.Write(conn); err != nil {
		f.t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		f.t.Fatal(err)
	}
	line, err := bufio.NewReaderSize(conn, 16).ReadString('\n')
	if err != nil && line == "" {
		f.t.Fatalf("presence reply: %v", err)
	}
	if line != "HTTP/1.1 200 OK\r\n" {
		f.t.Fatalf("presence reply = %q; want 200", line)
	}
	return conn
}

func closeConn(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestHeldConnectionKeepsSessionAfterAnotherPageCloses(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{closeGrace: shortGrace})
	done, _ := f.serveRun()
	conn := f.hold("terminal")
	f.postPageClosed()
	assertStillRunning(t, done, 5*shortGrace, "a client held a connection")
	closeConn(t, conn)
	if res := waitRun(t, done); res.outcome != server.PageClosed || res.err != nil {
		t.Errorf("Run after the held connection closed = %v, %v; want PageClosed", res.outcome, res.err)
	}
}

func TestHeldReportsTheFirstHeldConnection(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{closeGrace: longGrace})
	f.serveRun()
	f.postPageClosed()
	select {
	case <-f.srv.Held():
		t.Fatal("Held is closed before a client held a connection")
	default:
	}
	closeConn(t, f.hold("pane"))
	select {
	case <-f.srv.Held():
	default:
		t.Error("Held is open after a client held a connection")
	}
	f.hold("terminal")
}

func TestReconnectKeepsSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{closeGrace: longGrace})
	done, _ := f.serveRun()
	closeConn(t, f.hold("terminal"))
	f.hold("terminal")
	assertStillRunning(t, done, 3*longGrace, "the client connected again")
}

func TestSessionEndEndsHeldReplyCleanly(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{closeGrace: longGrace})
	done, _ := f.serveRun()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+f.addr+"/api/presence", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Rvw-Page", "terminal")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	f.mustStatus(f.do(http.MethodPost, "/api/cancel", ""), http.StatusNoContent, "cancel")
	if body, err := io.ReadAll(resp.Body); err != nil || len(body) != 0 {
		t.Errorf("the held reply ended with %q, %v; want no body and no error", body, err)
	}
	if res := waitRun(t, done); res.outcome != server.Cancelled || res.err != nil {
		t.Errorf("Run = %v, %v; want Cancelled", res.outcome, res.err)
	}
}
