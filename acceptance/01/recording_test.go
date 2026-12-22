//go:build darwin

package wire_test

import (
	"encoding/json/jsontext"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

// exchange is one request of the scenario and its masked reply.
type exchange struct {
	name        string
	method      string
	path        string
	contentType string
	body        string
	status      int
	want        int // the status the scenario means to reach
}

// recording is every exchange with one build, in order.
type recording struct {
	t       *testing.T
	world   *support.World
	process *support.Process
	masks   []string // old and new strings, in pairs
	// versionsRandom masks comment versions: a refresh numbers the comments again in map order.
	versionsRandom bool
	exchanges      []exchange
}

// send sends a request, records the masked reply and returns the reply as it came.
func (r *recording) send(name string, want int, request support.Request) support.Reply {
	r.t.Helper()
	reply := r.process.Do(request)
	path, _, _ := strings.Cut(request.Path, "?")
	body := reply.Body
	if reply.Status == http.StatusOK {
		switch path {
		case "/api/status":
			body = editMembers(r.t, body, dropAddedStatusMembers)
		case "/api/session":
			body = editMembers(r.t, body, maskStatusInterval)
		}
	}
	if r.versionsRandom {
		body = commentVersions.ReplaceAllString(body, `"version":<version>`)
	}
	r.exchanges = append(r.exchanges, exchange{
		name: name, method: request.Method, path: r.mask(request.Path), want: want,
		status: reply.Status, contentType: reply.Header.Get("Content-Type"), body: r.mask(body),
	})
	return reply
}

var commentVersions = regexp.MustCompile(`"version":\d+`)

var times = regexp.MustCompile(`20\d\d-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)`)

func (r *recording) mask(s string) string {
	masks := append([]string{r.process.Token, "<token>", r.process.Address, "<address>", r.world.Root, "<root>"}, r.masks...)
	return times.ReplaceAllString(strings.NewReplacer(masks...).Replace(s), "<time>")
}

// dropAddedStatusMembers removes the two members the owner lets later work add to /api/status.
func dropAddedStatusMembers(name, value string) (string, bool) {
	return value, name != "draft" && name != "arrangement"
}

var wholeNumber = regexp.MustCompile(`^\d+$`)

// maskStatusInterval hides the number the owner lets later work change in /api/session.
func maskStatusInterval(name, value string) (string, bool) {
	if name == "status_interval_ms" && wholeNumber.MatchString(value) {
		return "<interval>", true
	}
	return value, true
}

// editMembers passes each member of a JSON object to edit, which returns the value to show and
// whether to keep the member. Every other byte stays as it is, in its order.
func editMembers(t *testing.T, object string, edit func(name, value string) (string, bool)) string {
	t.Helper()
	dec := jsontext.NewDecoder(strings.NewReader(object))
	if open, err := dec.ReadToken(); err != nil || open.Kind() != '{' {
		t.Errorf("the reply is not a JSON object: %v: %.200q", err, object)
		return object
	}
	var out strings.Builder
	end := int(dec.InputOffset())
	out.WriteString(object[:end])
	kept := 0
	for dec.PeekKind() == '"' {
		name, err := dec.ReadToken()
		if err != nil {
			t.Errorf("read a member name: %v", err)
			return object
		}
		member := name.String()
		value, err := dec.ReadValue()
		if err != nil {
			t.Errorf("read member %q: %v", member, err)
			return object
		}
		start := end
		end = int(dec.InputOffset())
		shown, keep := edit(member, string(value))
		if !keep {
			continue
		}
		text := object[start:end-len(value)] + shown
		if kept == 0 {
			text = strings.TrimPrefix(text, ",")
		}
		out.WriteString(text)
		kept++
	}
	out.WriteString(object[end:])
	return out.String()
}

// difference describes how got differs from want, or returns "" when they are equal.
func difference(want, got exchange) string {
	var lines []string
	if want.status != got.status {
		lines = append(lines, fmt.Sprintf("status: base %d, current %d", want.status, got.status))
	}
	if want.contentType != got.contentType {
		lines = append(lines, fmt.Sprintf("Content-Type: base %q, current %q", want.contentType, got.contentType))
	}
	if want.body != got.body {
		at := 0
		for at < min(len(want.body), len(got.body)) && want.body[at] == got.body[at] {
			at++
		}
		lines = append(lines, fmt.Sprintf("body, from byte %d of the masked reply:\n\tbase    %s\n\tcurrent %s",
			at, excerpt(want.body, at), excerpt(got.body, at)))
	}
	return strings.Join(lines, "\n")
}

func excerpt(body string, at int) string {
	from, to := max(at-80, 0), min(at+160, len(body))
	text := fmt.Sprintf("%q", body[from:to])
	if from > 0 {
		text = "…" + text
	}
	if to < len(body) {
		text += "…"
	}
	return text
}
