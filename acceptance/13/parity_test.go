//go:build darwin

// Package parity_test checks that the terminal UI does what the web UI does: review steps, interface changes,
// earlier comments, refresh, hidden whitespace, every key of the README, search, and the way to the browser.
package parity_test

import (
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

func TestMain(m *testing.M) {
	code := m.Run()
	support.StopSharedChrome()
	os.Exit(code)
}

func TestStepsInterfaceAndEarlierComments(t *testing.T) {
	t.Parallel()
	const fillers, remark = 35, "Chipped on the handle."
	steps := []string{"Pour the water", "saucer/rim.txt", "cups/blue.txt", "Set the table", "tray/oak.txt", "brew/brew.go", "lamp/wick.txt"}
	table := steps[4:]
	w := support.NewWorld(t)
	w.Env = []string{goBuildCache(t)}
	w.Write("go.mod", "module example.com/tea\n\ngo 1.22\n")
	w.Write("brew/brew.go", "package brew\n\nfunc Steep(minutes int) int { return minutes }\n")
	w.Commit("base")
	w.Git("checkout", "-q", "-b", "feature")
	w.Write("brew/brew.go", "package brew\n\nfunc Steep(minutes, cups int) int { return minutes * cups }\n")
	for name, text := range map[string]string{"saucer/rim.txt": "gilded", "cups/blue.txt": "glazed", "tray/oak.txt": "oiled", "lamp/wick.txt": "trimmed"} {
		w.Write(name, text+"\n")
	}
	for n := range fillers {
		w.Write(fmt.Sprintf("spare/f%02d.txt", n+1), "spare\n")
	}
	w.Commit("feature")
	binary := support.BuildCurrent(t)

	first := w.Start(binary, "branch", "main")
	must(t, first, http.MethodPut, "/api/comments/earlier", fmt.Sprintf(`{"target":{"target":"line","file":%d,"side":"new","line":1},"body":%q}`,
		load(t, first).index(t, "cups/blue.txt"), remark), "If-None-Match", "*")
	must(t, first, http.MethodPost, "/api/finish", "")
	if code := first.WaitExit(); code != 0 {
		t.Fatalf("the earlier round exited %d, want 0; stderr:\n%s", code, first.Stderr())
	}
	w.Write("tray/oak.txt", "oiled twice\n")
	w.Commit("agent edit")

	seed := w.SeedFile("seed.json", fmt.Sprintf(`{"steps":[{"title":%q,"files":[%q,%q]},{"title":%q,"files":[%q,%q,%q]}]}`,
		steps[0], steps[1], steps[2], steps[3], steps[4], steps[5], steps[6]))
	p := w.Start(binary, "branch", "main", "--seed", seed)
	review := load(t, p)
	if got, want := len(review.Files), len(steps)-2+fillers; got != want {
		t.Fatalf("the review has %d changed files, want %d", got, want)
	}
	must(t, p, http.MethodPut, "/api/viewed", fmt.Sprintf(`{"files":[%d],"viewed":true}`, review.index(t, "lamp/wick.txt")))
	terminal := w.StartTerminal(support.TerminalOptions{Columns: 140, Rows: 60}, binary, "attach")

	screen := terminal.WaitFor("the list with the focus and its last step file", func(s support.Screen) bool {
		return inList(s) && listShows(s, "lamp/wick.txt") && listShows(s, "spare")
	})
	if got := listed(screen, append([]string{"spare"}, steps...)); !slices.Equal(got, append(slices.Clone(steps), "spare")) {
		t.Errorf("the list shows, top to bottom, %q; want the steps in the seed's order before the other files: %q", got, steps)
	}

	moveInList(terminal, "saucer/rim.txt")
	screen = terminal.WaitFor("the diff of saucer/rim.txt", func(s support.Screen) bool { return s.Contains("gilded") })
	if screen.Contains(remark) {
		t.Errorf("the earlier comment on cups/blue.txt shows on saucer/rim.txt:\n%s", screen)
	}
	moveInList(terminal, "cups/blue.txt")
	terminal.WaitFor("the earlier comment on its file", func(s support.Screen) bool { return s.Contains("glazed") && s.Contains(remark) })

	moveInList(terminal, "Set the table")
	terminal.Send("v")
	waitViewed(t, p, "v on the step's heading", table...)

	waitForAnalysis(terminal)
	terminal.Send("3")
	terminal.WaitFor("the function in the list of interface changes, marked breaking", func(s support.Screen) bool {
		return s.Contains(interfaceShown) && slices.ContainsFunc(listPanel(s), func(row string) bool {
			return strings.Contains(row, "Steep") && strings.Contains(row, "breaking")
		})
	})
}

func TestRefreshAndHideWhitespace(t *testing.T) {
	t.Parallel()
	const noticeLimit, remark = 15 * time.Second, "Too bitter?"
	text := func(fifth, fortieth string) string {
		lines := make([]string, 60)
		for n := range lines {
			lines[n] = fmt.Sprintf("leaf %02d", n+1)
		}
		lines[4], lines[39] = fifth, fortieth
		return strings.Join(lines, "\n") + "\n"
	}
	w := support.NewWorld(t)
	w.Write("tea.txt", text("leaf 05", "leaf 40"))
	w.Commit("base")
	w.Write("tea.txt", text("steeped long", "leaf 40"))
	binary := support.BuildCurrent(t)
	p := w.Start(binary, "uncommitted")
	must(t, p, http.MethodPut, "/api/comments/remark", fmt.Sprintf(`{"target":{"target":"line","file":0,"side":"new","line":5},"body":%q}`, remark),
		"If-None-Match", "*")
	terminal := w.StartTerminal(support.TerminalOptions{Rows: 60}, binary, "attach")
	terminal.WaitFor("the changed line and its comment", func(s support.Screen) bool { return s.Contains("steeped long") && s.Contains(remark) })

	w.Write("tea.txt", text("steeped twice", "    leaf 40"))
	changed := time.Now()
	terminal.WaitFor("a notice that the changes under review have changed", func(s support.Screen) bool {
		return s.Contains("changes under review have changed")
	})
	if took := time.Since(changed); took > noticeLimit {
		t.Errorf("the notice showed %v after the files changed, want at most %v", took, noticeLimit)
	}

	terminal.Send("r")
	terminal.WaitFor("the new text, the indentation change and the comment after the refresh", func(s support.Screen) bool {
		return s.Contains("steeped twice") && !s.Contains("steeped long") && showsChange(s, "leaf 40") && s.Contains(remark)
	})
	want := []support.Comment{{ID: "remark", Author: "human", Body: remark, Target: support.Target{Kind: "file", Path: "tea.txt"}}}
	if got := load(t, p).Comments; !slices.Equal(got, want) {
		t.Errorf("comments after the refresh:\n%+v\nwant:\n%+v", got, want)
	}

	terminal.Send("h")
	terminal.WaitFor("the diff without the indentation change after h", func(s support.Screen) bool {
		return s.Contains("steeped twice") && !showsChange(s, "leaf 40")
	})
}

func TestReadmeKeys(t *testing.T) {
	t.Parallel()
	const earlyRemark, lateRemark = "Rinse the pot.", "Cover the pot."
	const start, middle, end = "aaaa", "mmmm", "zzzz"
	digits := func(from, to int) string {
		var out strings.Builder
		for n := from; n < to; n++ {
			fmt.Fprintf(&out, "%03d.", n)
		}
		return out.String()
	}
	long := start + digits(100, 134) + middle + digits(200, 238) + end
	const before, after = "brisk at dawn", "brisk at dusk"
	shown := map[string]string{"assam": "malty 25", "bancha": "grassy", "ceylon": after, "darjeeling": "floral"}
	shows := func(name string) func(support.Screen) bool {
		return func(s support.Screen) bool {
			for other, text := range shown {
				if s.Contains(text) != (other == name) {
					return false
				}
			}
			return s.Contains(filesShown)
		}
	}
	w := support.NewWorld(t)
	assam := func(changed string) string {
		var text strings.Builder
		for n := range 80 {
			word := "plain"
			if n%20 == 4 {
				word = changed
			}
			fmt.Fprintf(&text, "%s %02d\n", word, n+1)
		}
		return text.String()
	}
	w.Write("assam.txt", assam("weak"))
	w.Write("bancha.txt", "water\n")
	w.Write("ceylon.txt", before+"\nwater\nmilk\nshort\n")
	w.Write("darjeeling.txt", "water\n")
	w.Commit("base")
	w.Write("assam.txt", assam("malty"))
	w.Write("bancha.txt", "grassy\n")
	w.Write("ceylon.txt", after+"\nwater\nmilk\n"+long+"\n")
	w.Write("darjeeling.txt", "floral\n")
	seed := w.SeedFile("seed.json", fmt.Sprintf(`{"comments":[
		{"target":"line","path":"assam.txt","side":"new","line":45,"body":%q},
		{"target":"line","path":"assam.txt","side":"new","line":65,"body":%q}]}`, earlyRemark, lateRemark))
	binary := support.BuildCurrent(t)
	p := w.Start(binary, "uncommitted", "--seed", seed)
	terminal := w.StartTerminal(support.TerminalOptions{Columns: 160, Rows: 80}, binary, "attach")

	terminal.WaitFor("the first file", func(s support.Screen) bool { return inList(s) && shows("assam")(s) && s.Contains(lateRemark) })
	terminal.Send("j")
	terminal.WaitFor("the second file after j", shows("bancha"))
	terminal.Send("k")
	terminal.WaitFor("the first file after k", shows("assam"))

	focusDiff(terminal)
	hunk := hunkAtCursor(terminal.Screen())
	for _, step := range []struct {
		key  string
		move int
	}{{"n", 1}, {"n", 1}, {"p", -1}} {
		hunk += step.move
		terminal.Send(step.key)
		terminal.WaitFor(fmt.Sprintf("the cursor in hunk %d after %s", hunk, step.key), func(s support.Screen) bool { return hunkAtCursor(s) == hunk })
	}
	for _, step := range []struct{ key, remark string }{{"]", earlyRemark}, {"]", lateRemark}, {"[", earlyRemark}} {
		terminal.Send(step.key)
		terminal.WaitFor(fmt.Sprintf("the cursor at the comment %q after %s", step.remark, step.key), atComment(step.remark))
	}

	terminal.Send("c")
	terminal.WaitFor("the editor after c", editing)
	terminal.Send(support.KeyEscape)
	terminal.WaitFor("the review without a question after Esc in the empty editor", inDiff)

	must(t, p, http.MethodPut, "/api/viewed", fmt.Sprintf(`{"files":[%d],"viewed":true}`, load(t, p).index(t, "bancha.txt")))
	terminal.WaitFor("one viewed file in the header", func(s support.Screen) bool { return s.Contains("1/4 viewed") })
	terminal.Send("v")
	terminal.WaitFor("the next file that is not viewed after v", shows("ceylon"))
	waitViewed(t, p, "v on assam.txt", "assam.txt", "bancha.txt")

	focusDiff(terminal)
	terminal.Send("w")
	terminal.WaitFor("the start and the end of the long line after w", func(s support.Screen) bool { return s.Contains(start) && s.Contains(end) })
	terminal.Send("w")
	terminal.WaitFor("the long line cut again after a second w", func(s support.Screen) bool { return s.Contains(start) && !s.Contains(end) })

	sideBySide := func(s support.Screen) bool {
		left, foundLeft := s.Find(before)
		right, foundRight := s.Find(after)
		return foundLeft && foundRight && left.Y == right.Y
	}
	terminal.Send("s")
	terminal.WaitFor("the old and the new line on one row after s", sideBySide)
	pressUntil(terminal, keyRight, "the middle of the long line", func(s support.Screen) bool { return s.Contains(middle) && !s.Contains(start) })
	pressUntil(terminal, keyLeft, "the start of the long line", func(s support.Screen) bool { return s.Contains(start) && sideBySide(s) })
	terminal.Send("s")
	terminal.WaitFor("the old line above the new one after a second s", func(s support.Screen) bool {
		return s.Contains(before) && s.Contains(after) && !sideBySide(s)
	})

	terminal.Send("/")
	terminal.Send("darj")
	terminal.WaitFor("the one file that matches in the list after / and darj", func(s support.Screen) bool {
		others := slices.DeleteFunc(slices.Collect(maps.Keys(shown)), func(name string) bool { return name == "darjeeling" })
		return listShows(s, "darjeeling.txt") && !slices.ContainsFunc(others, func(name string) bool { return listShows(s, name+".txt") })
	})
}

func TestViewKeysAndKeyWindow(t *testing.T) {
	t.Parallel()
	const readmeKeys = "j k n p ] [ c v s w ← → / d D ctrl+k ctrl+s esc"
	const globalKeys = "1 2 3 tab j k d D / ctrl+k ctrl+s r h o esc ? q ctrl+c ↑ ↓ pgup pgdn home end"
	const panelKeys = "enter v t ← → n p ] [ c C V x s w S f b B X a y"
	titles := []string{"First pour", "Second pour", "Third pour"}
	w := support.NewWorld(t)
	w.Env = []string{goBuildCache(t)}
	w.Write("brew.go", "package brew\n\nfunc Steep(minutes int) int { return minutes }\n")
	w.Write("notes.txt", "rinse\n")
	w.Commit("base")
	w.Write("brew.go", "package brew\n\nfunc Steep(minutes, cups int) int { return minutes * cups }\n")
	w.Write("notes.txt", "scald\n")
	seed := w.SeedFile("seed.json", `{
		"comments":[{"target":"line","path":"notes.txt","side":"new","line":1,"body":"Scald it twice."}],
		"interface":[{"name":"Steep","impact":"breaking","old":{"path":"brew.go","start":3,"end":3},"new":{"path":"brew.go","start":3,"end":3}}],
		"diagrams":[
			{"title":"First pour","nodes":[{"id":"kettle","label":"Kettle"}],"edges":[]},
			{"title":"Second pour","nodes":[{"id":"strainer","label":"Strainer"}],"edges":[]},
			{"title":"Third pour","nodes":[{"id":"saucer","label":"Saucer"}],"edges":[]}]}`)
	binary := support.BuildCurrent(t)
	w.Start(binary, "uncommitted", "--seed", seed)
	terminal := w.StartTerminal(support.TerminalOptions{Columns: 140, Rows: 30}, binary, "attach")

	shownTitles := func(s support.Screen) []string {
		return slices.DeleteFunc(slices.Clone(titles), func(title string) bool { return !s.Contains(title) })
	}
	diagram := func(n int) func(support.Screen) bool {
		return func(s support.Screen) bool {
			return s.Contains(diagramsShown) && slices.Equal(shownTitles(s), titles[n-1:n])
		}
	}
	file := func(s support.Screen) bool {
		return s.Contains(filesShown) && s.Contains("minutes * cups") && len(shownTitles(s)) == 0
	}
	terminal.WaitFor("the first diagram", diagram(1))
	for _, step := range []struct {
		key, what string
		shown     func(support.Screen) bool
	}{
		{"d", "the second diagram", diagram(2)},
		{support.KeyEscape, "the file", file},
		{"d", "the diagram shown last, the second", diagram(2)},
		{"d", "the third diagram", diagram(3)},
		{"D", "the second diagram", diagram(2)},
		{"3", "the interface changes", func(s support.Screen) bool {
			return s.Contains(interfaceShown) && listShows(s, "Steep") && len(shownTitles(s)) == 0
		}},
		{"2", "a diagram", func(s support.Screen) bool { return s.Contains(diagramsShown) && len(shownTitles(s)) == 1 }},
		{"1", "the file", file},
	} {
		terminal.Send(step.key)
		terminal.WaitFor(fmt.Sprintf("%s after %q", step.what, step.key), step.shown)
	}

	focusDiff(terminal)
	fromDiff := readKeyWindow(terminal)
	terminal.Send(support.KeyTab)
	terminal.WaitFor("the list with the focus", inList)
	fromList := readKeyWindow(terminal)
	for panel, got := range map[string][]string{"diff": fromDiff, "list": fromList} {
		for key := range strings.FieldsSeq(readmeKeys + " " + globalKeys + " " + panelKeys) {
			if !slices.Contains(got, key) {
				t.Errorf("the key window opened in the %s does not list %s; it lists %q", panel, key, got)
			}
		}
	}
	checkOrder(t, "diff", fromDiff, []string{"n", "s", "V"}, []string{"t", "f"})
	checkOrder(t, "list", fromList, []string{"t"}, []string{"n", "f"})

	focusDiff(terminal)
	terminal.Resize(40, 30)
	terminal.WaitFor(`the bottom row "c comment  tab list  ? keys" at 40 columns`, func(s support.Screen) bool {
		return strings.TrimSpace(bottomRow(s)) == "c comment  tab list  ? keys"
	})
}

func TestSearchFindsFilesLinesAndText(t *testing.T) {
	t.Parallel()
	const better, worse, marker = "web/src/api.ts", "internal/api/tests.go", "needle marker"
	numbered := func(word string, lines, changed int, text string) string {
		var out strings.Builder
		for n := range lines {
			if n+1 == changed {
				out.WriteString(text + "\n")
				continue
			}
			fmt.Fprintf(&out, "%s %d\n", word, n+1)
		}
		return out.String()
	}
	w := support.NewWorld(t)
	w.Env = []string{goBuildCache(t)}
	w.Write(better, "export {};\n")
	w.Write(worse, "package api\n")
	w.Write("long.txt", numbered("long", 300, 0, ""))
	w.Write("kettle.txt", "water\n")
	w.Commit("base")
	w.Write(better, "export const api = 1;\n")
	w.Write(worse, "package api\n\nvar tests int\n")
	w.Write("long.txt", numbered("long", 300, 10, "long ten"))
	w.Write("kettle.txt", numbered("kettle", 90, 77, "a "+marker+" here"))
	binary := support.BuildCurrent(t)
	w.Start(binary, "uncommitted")
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
	terminal.WaitFor("the review", inList)
	search := func(query, what string, found func(rows []string) bool) support.Screen {
		terminal.Send(keyCtrlK)
		terminal.WaitFor("the search dialog after Ctrl+K", dialogOpen)
		terminal.Send(query)
		return terminal.WaitFor(what+" in the search dialog after "+query, func(s support.Screen) bool {
			rows := dialogRows(s)
			return rowWith(rows, query) >= 0 && found(rows)
		})
	}
	open := func(what, line string) {
		terminal.Send(support.KeyEnter)
		terminal.WaitFor(what, func(s support.Screen) bool {
			return !dialogOpen(s) && s.Contains(filesShown) && atLine(s, line)
		})
	}

	screen := search("apits", "only the two files that match", func(rows []string) bool {
		return rowWith(rows, better) >= 0 && rowWith(rows, worse) >= 0 && rowWith(rows, "kettle.txt") < 0
	})
	if rows := dialogRows(screen); rowWith(rows, better) > rowWith(rows, worse) {
		t.Errorf("%s stands below %s for apits:\n%s", better, worse, screen)
	}
	terminal.Send(support.KeyEscape)
	terminal.WaitFor("the review after Esc", func(s support.Screen) bool { return !dialogOpen(s) })

	search("long.txt:12", "long.txt below the query", func(rows []string) bool {
		return len(slices.DeleteFunc(slices.Clone(rows), func(row string) bool { return !strings.Contains(row, "long.txt") })) > 1
	})
	open("long.txt with the cursor on line 12", "long 12")
	search(":250", "the query", func([]string) bool { return true })
	open("line 250 of the shown file", "long 250")
	search("#"+marker, "the file, the line and its text", func(rows []string) bool {
		return slices.ContainsFunc(rows, func(row string) bool {
			return strings.Contains(row, "kettle.txt:77") && strings.Contains(row, marker)
		})
	})
	open("kettle.txt with the cursor on line 77", "a "+marker+" here")
}

func TestReviewContinuesInTheBrowser(t *testing.T) {
	t.Parallel()
	const limit, written, added = 5 * time.Second, "Steep it longer", ", and stir."
	w := support.NewWorld(t)
	w.RecordCalls("open")
	w.Write("tea.txt", "water\n")
	w.Commit("base")
	w.Write("tea.txt", "tea\n")
	binary := support.BuildCurrent(t)
	p := w.Start(binary, "uncommitted")
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")

	terminal.WaitFor("the changed line", func(s support.Screen) bool { return showsChange(s, "tea") })
	focusDiff(terminal)
	terminal.Send("c")
	terminal.WaitFor("the editor", editing)
	terminal.Send(written + support.KeyCtrlS)
	terminal.WaitFor("the saved comment", func(s support.Screen) bool { return inDiff(s) && s.Contains(written) })

	before := len(w.Calls("open"))
	terminal.Send("o")
	url := waitOpened(t, w, before)
	if want := "http://" + p.Address + "/#token=" + p.Token; url != want {
		t.Fatalf("the browser key opened %q, want the review's own URL %q", url, want)
	}
	tab := support.SharedChrome(t).OpenTab(t)
	inPage := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v\n%s", what, err, tab.Report())
		}
	}
	inPage("load the opened URL", tab.Navigate(url))
	inPage("find the comment", tab.WaitTrue("the terminal's comment", hasComment(written)))
	if !terminal.Running() {
		t.Fatalf("the terminal UI ended after it opened the browser, with exit status %d", terminal.WaitExit())
	}

	const editor = `document.querySelector(".d-editor textarea")`
	inPage("edit the comment", tab.Click("Edit", button(".d-comment", "Edit"), 0))
	inPage("open the editor", tab.WaitTrue("the focused editor", editor+` !== null && document.activeElement === `+editor))
	inPage("go to the end of the text", tab.Eval(editor+`.setSelectionRange(1000, 1000)`, nil))
	inPage("continue the text", tab.InsertText(added))
	inPage("save the comment", tab.Key("Enter", "Enter", 13, support.ModMeta))
	inPage("save the comment", tab.WaitTrue("the edited comment", hasComment(written+added)))
	saved := time.Now()
	terminal.WaitFor("the text edited in the browser", func(s support.Screen) bool { return s.Contains(written + added) })
	if took := time.Since(saved); took > limit {
		t.Errorf("the terminal showed the browser's edit %v after it was saved, want at most %v", took, limit)
	}

	inPage("open Finish", tab.Click("Finish…", button("header", "Finish…"), 0))
	inPage("open Finish", tab.WaitTrue("the dialog", `document.querySelector("dialog[open]") !== null`))
	inPage("send the review", tab.Click("Send review", button("dialog", "Send review"), 0))
	if code := p.WaitExit(); code != 0 {
		t.Errorf("rvw exited %d, want 0; stderr:\n%s", code, p.Stderr())
	}
	if out := p.Stdout(); strings.Count(out, written) != 1 || !strings.Contains(out, written+added) {
		t.Errorf("rvw printed\n%s\nwant the edited comment %q once", out, written+added)
	}
}
