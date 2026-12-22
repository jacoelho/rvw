//go:build darwin

// Package ranking_test checks that the server ranks the changed files for a file search, and that
// the web page shows them in the server's order.
package ranking_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

const waitLimit = 10 * time.Second

func TestMain(m *testing.M) {
	code := m.Run()
	support.StopSharedChrome()
	os.Exit(code)
}

func TestFileSearchRanking(t *testing.T) {
	const renamedText = "one\ntwo\nthree\nfour\nfive\nsix\n"
	w := support.NewWorld(t)
	w.Write("legacy/oldname_util.txt", renamedText)
	w.Commit("base")
	w.Git("rm", "-q", "legacy/oldname_util.txt")
	w.Write("moved/renamed.txt", renamedText)
	w.Write("a.txt", "a\n")
	w.Write("a/store.go", "package a\n")
	w.Write("b/store.go", "package b\n")
	w.Write("internal/api/tests.go", "package api\n")
	w.Write("web/src/api.ts", "export {};\n")
	var fill []string
	for i := range 60 {
		name := fmt.Sprintf("fill/f%02d.txt", i)
		w.Write(name, fmt.Sprintf("fill %d\n", i))
		fill = append(fill, name)
	}
	w.Commit("change")
	p := w.Start(support.BuildCurrent(t), "last")

	searches := []struct {
		name  string
		query string
		want  []string
	}{
		{name: "no text", query: "", want: slices.Concat([]string{"a/store.go", "b/store.go"}, fill[:48])},
		{name: "scattered letters", query: "apits", want: []string{"web/src/api.ts", "internal/api/tests.go"}},
		{name: "old path of a rename", query: "oldname", want: []string{"moved/renamed.txt"}},
		{name: "equal scores", query: "store", want: []string{"a/store.go", "b/store.go"}},
		{name: "60 matches", query: "fill", want: fill[:50]},
	}
	for _, tc := range searches {
		t.Run("API with "+tc.name, func(t *testing.T) {
			got, err := searchFiles(t, p, tc.query)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("files for %q = %q, want %q", tc.query, got, tc.want)
			}
		})
	}
	t.Run("page", func(t *testing.T) {
		page := p.OpenPage(t)
		page.OpenSearch()
		for _, tc := range searches {
			if tc.query != "" {
				page.Search(tc.query)
			}
			expectFound(t, page, tc.name, tc.query, tc.want)
		}
	})
	t.Run("page with a reply in reverse order", func(t *testing.T) {
		page := p.OpenPage(t)
		page.Eval(reverseFilesReplies, nil)
		page.OpenSearch()
		page.Search("apits")
		expectFound(t, page, "reversed reply", "apits", []string{"internal/api/tests.go", "web/src/api.ts"})
	})
}

func searchFiles(t *testing.T, p *support.Process, query string) ([]string, error) {
	t.Helper()
	var session struct {
		Files []struct {
			NewPath string `json:"new_path"`
		} `json:"files"`
	}
	if err := getJSON(p, "/api/session", &session); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Files []struct {
			File int `json:"file"`
		} `json:"files"`
	}
	if err := getJSON(p, "/api/files?q="+url.QueryEscape(query), &reply); err != nil {
		return nil, err
	}
	var paths []string
	for _, f := range reply.Files {
		if f.File < 0 || f.File >= len(session.Files) {
			return nil, fmt.Errorf("the reply for %q names file %d of %d", query, f.File, len(session.Files))
		}
		paths = append(paths, session.Files[f.File].NewPath)
	}
	return paths, nil
}

func getJSON(p *support.Process, path string, out any) error {
	reply := p.Do(support.Request{Method: http.MethodGet, Path: path})
	if reply.Status != http.StatusOK {
		return fmt.Errorf("GET %s: status %d, want 200; body %s", path, reply.Status, reply.Body)
	}
	if err := json.Unmarshal([]byte(reply.Body), out); err != nil {
		return fmt.Errorf("GET %s: %w; body %s", path, err, reply.Body)
	}
	return nil
}

const reverseFilesReplies = `(() => {
	const real = window.fetch;
	window.fetch = async (input, init) => {
		const reply = await real(input, init);
		const url = new URL(input instanceof Request ? input.url : String(input), location.href);
		if (url.pathname !== "/api/files" || !reply.ok) return reply;
		const body = await reply.json();
		body.files.reverse();
		return new Response(JSON.stringify(body), { status: reply.status, headers: reply.headers });
	};
})()`

// expectFound waits until the palette lists want, and reports the files it last listed when it does
// not. The palette mounts only the rows near its scroll position, so the rows are read at both ends.
func expectFound(t *testing.T, page *support.Page, name, query string, want []string) {
	t.Helper()
	var got []string
	for deadline := time.Now().Add(waitLimit); ; {
		rows := map[int]string{}
		for _, scrollTo := range []string{"list.scrollHeight", "0"} {
			var mounted map[int]string
			page.Eval(`(() => {
				const list = document.querySelector(".pal-list");
				const rows = Object.fromEntries([...list.querySelectorAll(".pal-row")].map((r) =>
					[r.dataset.row, r.querySelector(".pal-path:not(.old)")?.textContent ?? r.textContent]));
				list.scrollTop = `+scrollTo+`;
				return rows;
			})()`, &mounted)
			maps.Copy(rows, mounted)
			time.Sleep(20 * time.Millisecond)
		}
		got = got[:0]
		for _, i := range slices.Sorted(maps.Keys(rows)) {
			got = append(got, rows[i])
		}
		if slices.Equal(got, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("page, %s: files for %q = %q, want %q", name, query, got, want)
			return
		}
	}
}
