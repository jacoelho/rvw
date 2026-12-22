//go:build darwin

package parity_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	keyLeft        = "\x1b[D"
	keyRight       = "\x1b[C"
	keyCtrlK       = "\x0b"
	filesShown     = "[1 Files"
	diagramsShown  = "[2 Diagrams"
	interfaceShown = "[3 Interface"
	cursorMark     = "▸"
	panelEdge      = "│"
)

type session struct {
	Files []struct {
		Path string `json:"new_path"`
	} `json:"files"`
	Comments []support.Comment `json:"comments"`
	Viewed   []int             `json:"viewed"`
}

func load(t *testing.T, p *support.Process) session {
	t.Helper()
	reply := p.Do(support.Request{Method: http.MethodGet, Path: "/api/session"})
	var out session
	if err := json.Unmarshal([]byte(reply.Body), &out); err != nil || reply.Status != http.StatusOK {
		t.Fatalf("GET /api/session: status %d, %v: %s", reply.Status, err, reply.Body)
	}
	return out
}

func (s session) index(t *testing.T, path string) int {
	t.Helper()
	for i, file := range s.Files {
		if file.Path == path {
			return i
		}
	}
	t.Fatalf("the review has no file %s", path)
	return -1
}

func (s session) viewedPaths() []string {
	var paths []string
	for _, i := range s.Viewed {
		paths = append(paths, s.Files[i].Path)
	}
	slices.Sort(paths)
	return paths
}

func must(t *testing.T, p *support.Process, method, path, body string, header ...string) {
	t.Helper()
	request := support.Request{Method: method, Path: path, Body: body, Header: http.Header{}}
	for pair := range slices.Chunk(header, 2) {
		request.Header.Set(pair[0], pair[1])
	}
	if reply := p.Do(request); reply.Status >= http.StatusBadRequest {
		t.Fatalf("%s %s: status %d: %s", method, path, reply.Status, reply.Body)
	}
}

func waitViewed(t *testing.T, p *support.Process, action string, want ...string) {
	t.Helper()
	const limit = 10 * time.Second
	want = slices.Sorted(slices.Values(want))
	var got []string
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if got = load(t, p).viewedPaths(); slices.Equal(got, want) {
			return
		}
	}
	t.Fatalf("viewed files in GET /api/session %v after %s: %q, want %q", limit, action, got, want)
}

// waitOpened waits until open was called more than before times and returns the URL of the last call.
func waitOpened(t *testing.T, w *support.World, before int) string {
	t.Helper()
	const limit = 30 * time.Second
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if calls := w.Calls("open"); len(calls) > before {
			arguments := strings.Fields(calls[len(calls)-1])
			return arguments[len(arguments)-1]
		}
	}
	t.Fatalf("nothing called open within %v after the browser key", limit)
	return ""
}

// goBuildCache names the build cache of the tests' own go, because an analysis under the world's empty
// HOME would first compile the standard library.
func goBuildCache(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	return "GOCACHE=" + strings.TrimSpace(string(out))
}

// waitForAnalysis waits until the header offers the interface changes, which on a busy machine takes longer
// than a wait on the screen allows.
func waitForAnalysis(terminal *support.Terminal) {
	const limit = 90 * time.Second
	offered := func(s support.Screen) bool { return s.Contains("3 Interface") }
	for deadline := time.Now().Add(limit); time.Now().Before(deadline) && !offered(terminal.Screen()); {
		time.Sleep(50 * time.Millisecond)
	}
	terminal.WaitFor("the interface changes in the header", offered)
}

func bottomRow(s support.Screen) string {
	rows := s.Rows()
	return rows[len(rows)-1]
}

func inList(s support.Screen) bool {
	row := bottomRow(s)
	return strings.Contains(row, "enter go to diff") || strings.Contains(row, "enter fold")
}

func inDiff(s support.Screen) bool { return strings.Contains(bottomRow(s), "tab list") }

func editing(s support.Screen) bool { return strings.Contains(bottomRow(s), "ctrl+s save") }

func focusDiff(terminal *support.Terminal) {
	screen := terminal.WaitFor("the list or the diff with the focus", func(s support.Screen) bool { return inList(s) || inDiff(s) })
	if inDiff(screen) {
		return
	}
	terminal.Send(support.KeyTab)
	terminal.WaitFor("the diff with the focus after Tab", inDiff)
}

// listPanel is the part of each row left of the first line between panels.
func listPanel(s support.Screen) []string {
	rows := s.Rows()
	for i, row := range rows {
		rows[i], _, _ = strings.Cut(row, panelEdge)
	}
	return rows
}

func listShows(s support.Screen, text string) bool { return rowWith(listPanel(s), text) >= 0 }

func rowWith(rows []string, text string) int {
	return slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, text) })
}

// listed names the rows of the list that hold one of names, top to bottom, with neighbours of one name once.
func listed(s support.Screen, names []string) []string {
	var out []string
	for _, row := range listPanel(s) {
		for _, name := range names {
			if strings.Contains(row, name) {
				out = append(out, name)
			}
		}
	}
	return slices.Compact(out)
}

// cursor returns the position of the focused panel's cursor. It stands at the panel's left edge, where no
// mark of a folded group does.
func cursor(s support.Screen) (row int, text string, found bool) {
	for y, line := range s.Rows() {
		for part := range strings.SplitSeq(line, panelEdge) {
			if rest, ok := strings.CutPrefix(part, cursorMark); ok {
				return y, rest, true
			}
		}
	}
	return 0, "", false
}

// atLine reports whether the cursor is on the line of the diff with exactly this text.
func atLine(s support.Screen, line string) bool {
	_, text, found := cursor(s)
	return found && strings.TrimSpace(lineNumbers.ReplaceAllString(text, "")) == line
}

var lineNumbers = regexp.MustCompile(`^[ \d]*[-+]? `)

// moveInList moves the cursor from the top of the list down to the row with text.
func moveInList(terminal *support.Terminal, text string) {
	const home, limit = "\x1b[H", 60
	terminal.WaitFor("the list with the focus", inList)
	terminal.Send(home)
	terminal.WaitFor("the cursor at the top of the list after Home", func(s support.Screen) bool {
		y, _, found := cursor(s)
		return found && y == 3
	})
	for range limit {
		from, row, _ := cursor(terminal.Screen())
		if strings.Contains(row, text) {
			return
		}
		terminal.Send(support.KeyDown)
		terminal.WaitFor("the cursor one row lower after Down, on the way to "+text, func(s support.Screen) bool {
			y, _, found := cursor(s)
			return found && y > from
		})
	}
	terminal.WaitFor("the cursor at "+text, func(s support.Screen) bool {
		_, row, _ := cursor(s)
		return strings.Contains(row, text)
	})
}

// pressUntil sends key until the screen meets condition, waiting for each press to change the screen.
func pressUntil(terminal *support.Terminal, key, what string, condition func(support.Screen) bool) {
	const limit = 200
	for range limit {
		before := terminal.Screen()
		if condition(before) {
			return
		}
		terminal.Send(key)
		terminal.WaitFor(fmt.Sprintf("a change after %q, on the way to %s", key, what), func(s support.Screen) bool {
			return s.String() != before.String()
		})
	}
	terminal.WaitFor(fmt.Sprintf("%s after pressing %q %d times", what, key, limit), condition)
}

// hunkAtCursor counts the hunk headers down to the cursor.
func hunkAtCursor(s support.Screen) int {
	y, _, found := cursor(s)
	if !found {
		return -1
	}
	count := 0
	for _, row := range s.Rows()[:y+1] {
		if strings.Contains(row, "@@ ") {
			count++
		}
	}
	return count
}

// atComment reports whether the cursor is on a comment with a one-line body, or on the line above it.
func atComment(body string) func(support.Screen) bool {
	return func(s support.Screen) bool {
		y, _, found := cursor(s)
		at, shown := s.Find(body)
		return found && shown && at.Y >= y && at.Y-y <= 2
	}
}

// showsChange reports whether a removed or added line of the diff holds text after its indentation.
func showsChange(s support.Screen, text string) bool {
	changed := regexp.MustCompile(`[-+]\s*` + regexp.QuoteMeta(text))
	return slices.ContainsFunc(s.Rows(), changed.MatchString)
}

func dialogOpen(s support.Screen) bool { return dialogRows(s) != nil }

// dialogRows is what stands inside the box over the review, or nil without one. A comment's box has no
// right side.
func dialogRows(s support.Screen) []string {
	rows := s.Rows()
	for y, row := range rows {
		line := []rune(row)
		left, right := slices.Index(line, '╭'), slices.Index(line, '╮')
		if left < 0 || right < left {
			continue
		}
		inside := []string{}
		for _, below := range rows[y+1:] {
			line := []rune(below)
			if len(line) <= right || line[left] == '╰' {
				break
			}
			inside = append(inside, string(line[left+1:right]))
		}
		return inside
	}
	return nil
}

// readKeyWindow opens the key window and returns its keys in the order in which they first stand there,
// scrolling to the end when the window does not fit. It closes the window.
func readKeyWindow(terminal *support.Terminal) []string {
	const limit = 200
	open := func() []string {
		terminal.Send("?")
		return dialogRows(terminal.WaitFor("the key window after ?", dialogOpen))
	}
	closeWindow := func() {
		terminal.Send(support.KeyEscape)
		terminal.WaitFor("the review after Esc in the key window", func(s support.Screen) bool { return !dialogOpen(s) })
	}
	moved := func(from []string) func(support.Screen) bool {
		return func(s support.Screen) bool { rows := dialogRows(s); return rows != nil && !slices.Equal(rows, from) }
	}
	top := open()
	terminal.Send(support.KeyEnd)
	bottom := dialogRows(terminal.WaitFor("the end of the key window after End", moved(top)))
	closeWindow()

	rows := open()
	keys := keysIn(nil, rows)
	for range limit {
		if slices.Equal(rows, bottom) {
			break
		}
		terminal.Send(support.KeyDown)
		rows = dialogRows(terminal.WaitFor("the key window one row further after Down", moved(rows)))
		keys = keysIn(keys, rows)
	}
	closeWindow()
	return keys
}

// keysIn adds the keys of a window's rows that keys does not hold. A row is a key or a pair of keys, two
// spaces or more, and what they do.
func keysIn(keys, rows []string) []string {
	const arrows = "↑↓←→"
	for _, row := range rows {
		names, _, _ := strings.Cut(strings.TrimSpace(strings.Trim(row, " "+cursorMark)), "  ")
		for _, arrow := range arrows {
			names = strings.ReplaceAll(names, string(arrow), " "+string(arrow)+" ")
		}
		for name := range strings.FieldsSeq(names) {
			if !slices.Contains(keys, name) {
				keys = append(keys, name)
			}
		}
	}
	return keys
}

func checkOrder(t *testing.T, panel string, keys, first, later []string) {
	t.Helper()
	for _, a := range first {
		for _, b := range later {
			if at, after := slices.Index(keys, a), slices.Index(keys, b); at < 0 || after < 0 || at > after {
				t.Errorf("the key window opened in the %s lists %s at %d and %s at %d, want %s first; it lists %q", panel, a, at, b, after, a, keys)
			}
		}
	}
}

func hasComment(body string) string {
	return fmt.Sprintf(`[...document.querySelectorAll(".d-comment .c-body")].some((e) => e.textContent === %q)`, body)
}

func button(within, label string) string {
	return fmt.Sprintf(`[...document.querySelectorAll(%q)].find((b) => b.textContent.trim() === %q) ?? null`, within+" button", label)
}
