package server_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/gittest"
)

// searchDTO is the /api/search reply. It decodes strictly: a member not named here fails the test.
type searchDTO struct {
	Matches   []matchDTO `json:"matches"`
	Truncated bool       `json:"truncated"`
}

type matchDTO struct {
	Side     string `json:"side"`
	Before   string `json:"before"`
	Match    string `json:"match"`
	After    string `json:"after"`
	File     int    `json:"file"`
	Line     int    `json:"line"`
	CutStart bool   `json:"cut_start"`
	CutEnd   bool   `json:"cut_end"`
}

func decodeSearch(t *testing.T, body []byte) searchDTO {
	t.Helper()
	var s searchDTO
	if err := json.Unmarshal(body, &s, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return s
}

// withContext sends the request under ctx, so cancelling ctx disconnects the client.
func withContext(ctx context.Context) reqOption {
	return func(r *http.Request) { *r = *r.WithContext(ctx) }
}

// uniquePath names a changed file whose raw path must never appear in a reply.
const uniquePath = "only-here-5d1c.txt"

// searchRepo changes a modified file, a renamed file and a deleted file, each holding "zebra".
// The deleted file holds non-UTF-8 text and a NUL past git's binary check. A file holding "zebra"
// changes only its mode, so it is not searched.
func searchRepo(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.NewRepo(t)
	r.Write(uniquePath, "one\ntwo\n")
	r.Write("ren_old.txt", numberedLines("kept", 20)+"a zebra here\n")
	pad := strings.Repeat("padding line\n", 1000) // over git's 8000-byte binary check
	r.Write("del.txt", pad+"bad \xff zebra \xfe\nnul\x00zebra\n")
	r.Write("mode.sh", "zebra mode\n")
	r.Commit("base")
	r.Write(uniquePath, "one\n  before zebra after\nZEBRA upper\n")
	r.Remove("ren_old.txt")
	r.Write("ren_new.txt", numberedLines("kept", 20)+"a zebra here\n")
	r.Remove("del.txt")
	if err := os.Chmod(filepath.Join(r.Dir, "mode.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Commit("head")
	return r
}

func TestSearchReply(t *testing.T) {
	t.Parallel()
	f := newFixture(t, searchRepo(t), fixtureOptions{})
	f.serveHandler()
	s := f.session()
	mod, ren, del := s.fileIndex(t, uniquePath), s.fileIndex(t, "ren_new.txt"), s.fileIndex(t, "del.txt")
	if s.Files[ren].Status != "R" {
		t.Fatalf("ren_new.txt has status %q, want R", s.Files[ren].Status)
	}

	r := f.do(http.MethodGet, "/api/search?q=zebra", "")
	f.mustStatus(r, http.StatusOK, "search")
	if bytes.Contains(r.body, []byte(uniquePath)) || bytes.Contains(r.body, []byte("ren_new")) {
		t.Errorf("reply holds a raw path: %s", r.body)
	}
	got := decodeSearch(t, r.body)
	want := []matchDTO{
		{File: mod, Side: "new", Line: 2, Before: "  before ", Match: "zebra", After: " after"},
		{File: mod, Side: "new", Line: 3, Before: "", Match: "ZEBRA", After: " upper"},
		{File: ren, Side: "new", Line: 21, Before: "a ", Match: "zebra", After: " here"},
		{File: del, Side: "old", Line: 1001, Before: "bad � ", Match: "zebra", After: " �"},
		{File: del, Side: "old", Line: 1002, Before: "nul\x00", Match: "zebra", After: ""},
	}
	// The reply is ordered by file index then line.
	slices.SortFunc(want, func(a, b matchDTO) int { return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line)) })
	if got.Truncated {
		t.Error("truncated, want complete")
	}
	if len(got.Matches) != len(want) {
		t.Fatalf("matches %+v, want %+v", got.Matches, want)
	}
	for k := range want {
		if got.Matches[k] != want[k] {
			t.Errorf("match %d = %+v, want %+v", k, got.Matches[k], want[k])
		}
	}
	if !bytes.Contains(r.body, []byte(`"nul\u0000"`)) {
		t.Errorf("NUL is not escaped as \\u0000: %s", r.body)
	}
}

func TestSearchRejectsInvalidText(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	for name, query := range map[string]string{
		"no q":      "",
		"empty":     "?q=",
		"two runes": "?q=ab",
		"q twice":   "?q=abc&q=abc",
		"too long":  "?q=" + strings.Repeat("a", 257),
		"not UTF-8": "?q=ab%FFcd",
	} {
		r := f.do(http.MethodGet, "/api/search"+query, "")
		if r.status != http.StatusBadRequest || strings.TrimSpace(string(r.body)) == "" {
			t.Errorf("%s: status %d, body %q; want 400 with a reason", name, r.status, r.body)
		}
	}
}

func TestSearchTruncated(t *testing.T) {
	t.Parallel()
	repo := gittest.NewRepo(t)
	repo.Write("a.txt", "x\n")
	repo.Commit("base")
	repo.Write("a.txt", numberedLines("zebra", 600))
	repo.Commit("head")
	f := newFixture(t, repo, fixtureOptions{})
	f.serveHandler()
	r := f.do(http.MethodGet, "/api/search?q=zebra", "")
	f.mustStatus(r, http.StatusOK, "search")
	got := decodeSearch(t, r.body)
	if !got.Truncated || len(got.Matches) != 500 {
		t.Errorf("truncated %v with %d matches; want truncated with 500 (REQ-NAV-007)", got.Truncated, len(got.Matches))
	}
}

// TestSessionSearchLimits: the session document gives REQ-NAV-007's length rules for search text.
func TestSessionSearchLimits(t *testing.T) {
	t.Parallel()
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	var sess struct {
		Search struct {
			MinChars int `json:"min_chars"`
			MaxBytes int `json:"max_bytes"`
		} `json:"search"`
	}
	sr := f.do(http.MethodGet, "/api/session", "")
	f.mustStatus(sr, http.StatusOK, "session")
	decode(t, sr.body, &sess)
	if got := sess.Search; got.MinChars != 3 || got.MaxBytes != 256 {
		t.Errorf("session search limits = %d, %d; want 3, 256", got.MinChars, got.MaxBytes)
	}
}

// holdBothSlots starts two file views that hold the server's two file slots in a gated patch.
func holdBothSlots(t *testing.T, f *fixture) *gittest.Gate {
	t.Helper()
	g := gittest.NewGate(t, patchCommands)
	g.Hold()
	for range 2 {
		go func() { _, _ = f.send(http.MethodGet, "/api/file?i=0", "") }()
	}
	g.WaitHeld(2)
	return g
}

type searchReply struct {
	err error
	r   response
}

func sendAsync(f *fixture, path string, opts ...reqOption) <-chan searchReply {
	ch := make(chan searchReply, 1)
	go func() {
		r, err := f.send(http.MethodGet, path, "", opts...)
		ch <- searchReply{err: err, r: r}
	}()
	return ch
}

func await(t *testing.T, ch <-chan searchReply, what string) response {
	t.Helper()
	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("%s: %v", what, got.err)
		}
		return got.r
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no reply", what)
		return response{}
	}
}

// TestSearchWaitsForAFileSlot: a search runs git only once it holds a file slot. It relies on the
// server's two file slots.
func TestSearchWaitsForAFileSlot(t *testing.T) {
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	g := holdBothSlots(t, f)
	searches := gittest.NewGate(t, searchCommands)
	searches.Hold()

	reply := sendAsync(f, "/api/search?q=line")
	time.Sleep(500 * time.Millisecond)
	if n := searches.Held(); n != 0 {
		t.Fatalf("%d searches ran while both file slots were held; want none", n)
	}
	searches.Release()
	g.Release()
	f.mustStatus(await(t, reply, "search after the slots were freed"), http.StatusOK, "search after the slots were freed")
}

// TestInvalidSearchTakesNoSlot: invalid search text is refused before a file slot is taken.
func TestInvalidSearchTakesNoSlot(t *testing.T) {
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	holdBothSlots(t, f)
	r := await(t, sendAsync(f, "/api/search?q=ab"), "invalid search while both slots are held")
	if r.status != http.StatusBadRequest {
		t.Errorf("status %d, want 400", r.status)
	}
}

// TestMalformedRequestTakesNoSlot: a request that is certain to be refused gets its reply while both slots are held.
func TestMalformedRequestTakesNoSlot(t *testing.T) {
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	holdBothSlots(t, f)
	for path, want := range map[string]int{
		"/api/file": http.StatusBadRequest, "/api/file?i=99": http.StatusNotFound, "/api/file/context?i=0&from=2&to=1": http.StatusBadRequest,
		"/api/code?side=bad&path=a.txt": http.StatusBadRequest, "/api/interface/quotes?i=x": http.StatusBadRequest,
		"/api/interface/derived/quotes?d=x": http.StatusBadRequest,
	} {
		if r := await(t, sendAsync(f, path), path+" while both slots are held"); r.status != want {
			t.Errorf("%s: status %d, want %d", path, r.status, want)
		}
	}
}

// TestReplacedGenerationTakesNoSlot: a client that shows a replaced generation learns it without waiting for a file slot.
func TestReplacedGenerationTakesNoSlot(t *testing.T) {
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	holdBothSlots(t, f)
	r := await(t, sendAsync(f, "/api/file?i=0", withHeader("Rvw-Generation", "7")), "a file of another generation while both slots are held")
	if r.status != http.StatusConflict {
		t.Errorf("status %d, want 409", r.status)
	}
}

// TestMalformedQueryNamesTheQuery: the reason for a query that does not parse says that the query is at fault.
func TestMalformedQueryNamesTheQuery(t *testing.T) {
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	r := f.do(http.MethodGet, "/api/file?i=0&scope=%zz", "")
	if r.status != http.StatusBadRequest || !strings.HasPrefix(string(r.body), "query: ") {
		t.Errorf("status %d, body %q; want 400 and a reason that starts with \"query: \"", r.status, r.body)
	}
}

// TestSearchClientCancelStopsGit: when the client goes away during a search, its git process is
// stopped and its file slot freed. It relies on the server's two file slots.
func TestSearchClientCancelStopsGit(t *testing.T) {
	f := newFixture(t, smallRepo(t), fixtureOptions{})
	f.serveHandler()
	searches := gittest.NewGate(t, searchCommands)
	searches.Hold()
	ctx, cancel := context.WithCancel(t.Context())
	replies := []<-chan searchReply{
		sendAsync(f, "/api/search?q=line", withContext(ctx)),
		sendAsync(f, "/api/search?q=line", withContext(ctx)),
	}
	searches.WaitHeld(2)
	cancel()
	for _, ch := range replies {
		<-ch
	}
	gittest.RequireGone(t, searches.Log, 10*time.Second)
	// The gate is still held, so only freed slots let a file view through.
	r := await(t, sendAsync(f, "/api/file?i=0"), "file view after the searches were cancelled")
	f.mustStatus(r, http.StatusOK, "file view after the searches were cancelled")
}
