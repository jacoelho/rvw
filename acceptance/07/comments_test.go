//go:build darwin

// Package comments_test checks how a human writes, edits and deletes comments in the terminal UI, and
// that the terminal and the browser show each other's comments.
package comments_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

const editorHint = "ctrl+s save"

// tall shows a 60-line file, its comments and an editor without scrolling.
var tall = support.TerminalOptions{Columns: 120, Rows: 90}

func TestMain(m *testing.M) {
	code := m.Run()
	support.StopSharedChrome()
	os.Exit(code)
}

func TestEditorUnderLineSavesTwoLines(t *testing.T) {
	t.Parallel()
	w := newFileWorld(t)
	p, terminal := review(t, w, tall)
	focusDiff(terminal)
	moveTo(terminal, leaf(40))
	openEditor(terminal)
	terminal.Send("first" + support.KeyEnter + "second")
	terminal.WaitFor("line 40, first, second and line 41 below each other", inOrder(leaf(40), "first", "second", leaf(41)))
	terminal.Send(support.KeyCtrlS)
	got := p.WaitComments(t, "a comment", func(c []support.Comment) bool { return len(c) > 0 })
	checkComments(t, got, support.Comment{Body: "first\nsecond", Target: onLine("tea.txt", "new", 40)})
}

func TestEscapeAsksBeforeItDropsText(t *testing.T) {
	t.Parallel()
	w := newFileWorld(t)
	p, terminal := review(t, w, tall)
	focusDiff(terminal)
	moveTo(terminal, leaf(5))

	openEditor(terminal)
	terminal.Send(support.KeyEscape)
	terminal.WaitFor("the empty editor closed without a question", closed)

	openEditor(terminal)
	terminal.Send("steep it" + support.KeyEnter + "stir it" + support.KeyEnter + "sip it")
	kept := inOrder(leaf(5), "steep it", "stir it", "sip it", leaf(6))
	terminal.WaitFor("three lines in the editor", kept)
	ask(terminal, support.KeyEscape)
	terminal.Send("n")
	terminal.WaitFor("all three lines in the editor after n", func(s support.Screen) bool { return editing(s) && kept(s) })
	ask(terminal, support.KeyEscape)
	terminal.Send("y")
	terminal.WaitFor("no editor and no text after y", func(s support.Screen) bool {
		return closed(s) && !s.Contains("steep it") && !s.Contains("stir it") && !s.Contains("sip it")
	})
	checkComments(t, p.Comments(t))
}

func TestQuitWarnsOnlyAboutUnsavedText(t *testing.T) {
	t.Parallel()
	w := newFileWorld(t)
	p, terminal := review(t, w, tall)
	focusDiff(terminal)
	moveTo(terminal, leaf(5))
	warns := func(s support.Screen) bool { return strings.Contains(strings.ToLower(s.String()), "unsaved") }

	if s := ask(terminal, support.KeyCtrlC); warns(s) {
		t.Errorf("the quit question without an editor warns about unsaved text:\n%s", s)
	}
	terminal.Send("n")
	terminal.WaitFor("the review after n", closed)
	openEditor(terminal)
	if s := ask(terminal, support.KeyCtrlC); warns(s) {
		t.Errorf("the quit question with an empty editor warns about unsaved text:\n%s", s)
	}
	terminal.Send("n")
	terminal.WaitFor("the empty editor after n", editing)

	terminal.Send("half a thou")
	written := inOrder(leaf(5), "half a thou", leaf(6))
	terminal.WaitFor("the text in the editor", written)
	if s := ask(terminal, support.KeyCtrlC); !warns(s) {
		t.Errorf("the quit question does not say that unsaved text will be lost:\n%s", s)
	}
	terminal.Send("n")
	terminal.WaitFor("the text in the editor after n", func(s support.Screen) bool { return editing(s) && written(s) })
	ask(terminal, support.KeyCtrlC)
	terminal.Send("y")
	if code := terminal.WaitExit(); code != 0 {
		t.Errorf("rvw attach exited %d after y, want 0", code)
	}
	checkComments(t, p.Comments(t))
}

func TestEditAndDeleteAgentComments(t *testing.T) {
	t.Parallel()
	w := newFileWorld(t)
	seed := w.SeedFile("seed.json", `{"comments":[
		{"target":"line","path":"tea.txt","side":"new","line":5,"body":"\tif x {\n\t\treturn\n\t}"},
		{"target":"line","path":"tea.txt","side":"new","line":9,"body":"Warm the pot."}]}`)
	p, terminal := review(t, w, tall, "--seed", seed)
	focusDiff(terminal)
	terminal.WaitFor("both agent comments", func(s support.Screen) bool { return s.Contains("return") && s.Contains("Warm the pot.") })
	onComment := func(s support.Screen) bool {
		return strings.Contains(bottomRow(s), "enter edit") && strings.Contains(bottomRow(s), "x delete")
	}

	press(terminal, support.KeyDown, "the keys of the first comment in the bottom row", onComment)
	terminal.Send(support.KeyEnter)
	terminal.WaitFor("an editor", editing)
	terminal.Send(strings.Repeat(support.KeyDown, 3) + support.KeyEnd + "!" + support.KeyCtrlS)
	p.WaitComments(t, "the edited first comment", func(comments []support.Comment) bool {
		return slices.ContainsFunc(comments, func(c support.Comment) bool { return c.Author == "human" })
	})
	edited := support.Comment{Body: "    if x {\n        return\n    }!", Target: onLine("tea.txt", "new", 5)}
	second := support.Comment{Author: "agent", Body: "Warm the pot.", Target: onLine("tea.txt", "new", 9)}
	checkComments(t, p.Comments(t), edited, second)
	terminal.WaitFor("the edited comment instead of the editor", func(s support.Screen) bool { return closed(s) && s.Contains("}!") })

	press(terminal, support.KeyDown, "a line below the first comment", func(s support.Screen) bool {
		return strings.Contains(cursorRow(s), "leaf")
	})
	press(terminal, support.KeyDown, "the keys of the second comment in the bottom row", onComment)
	ask(terminal, "x")
	checkComments(t, p.Comments(t), edited, second)
	terminal.Send("n")
	terminal.WaitFor("the second comment after n", func(s support.Screen) bool { return onComment(s) && s.Contains("Warm the pot.") })
	checkComments(t, p.Comments(t), edited, second)
	ask(terminal, "x")
	terminal.Send("y")
	terminal.WaitFor("the first comment and not the second after y", func(s support.Screen) bool {
		return closed(s) && s.Contains("}!") && !s.Contains("Warm the pot.")
	})
	checkComments(t, p.Comments(t), edited)
}

func TestTerminalAndBrowserShareComments(t *testing.T) {
	t.Parallel()
	const limit = 5 * time.Second
	w := newFileWorld(t)
	p, terminal := review(t, w, tall)
	focusDiff(terminal)
	page := p.OpenPage(t)

	page.CommentOnLine(3, "Written in the browser.")
	saved := time.Now()
	terminal.WaitFor("the browser's comment", func(s support.Screen) bool { return s.Contains("Written in the browser.") })
	if took := time.Since(saved); took > limit {
		t.Errorf("the terminal showed the browser's comment %v after it was saved, want at most %v", took, limit)
	}

	moveTo(terminal, leaf(10))
	openEditor(terminal)
	terminal.Send("Written in the terminal." + support.KeyCtrlS)
	p.WaitComments(t, "the terminal's comment", func(c []support.Comment) bool { return len(c) == 2 })
	saved = time.Now()
	page.WaitTrue("the terminal's comment",
		`[...document.querySelectorAll(".d-comment .c-body")].some((e) => e.textContent === "Written in the terminal.")`)
	if took := time.Since(saved); took > limit {
		t.Errorf("the browser showed the terminal's comment %v after it was saved, want at most %v", took, limit)
	}
}

func TestCommentOnRangesAndSides(t *testing.T) {
	t.Parallel()
	const before, after = "brews slowly", "brews at once"
	w := support.NewWorld(t)
	var old strings.Builder
	for n := range 20 {
		if n+1 == 10 {
			old.WriteString(before + "\n")
			continue
		}
		fmt.Fprintf(&old, "stem %02d\n", n+1)
	}
	w.Write("urn.txt", old.String())
	w.Commit("base")
	w.Write("urn.txt", "lid\nhandle\n"+strings.Replace(old.String(), before, after, 1))
	writeLeaves(w)
	p, terminal := review(t, w, support.TerminalOptions{Columns: 160, Rows: 90})
	saved := 0
	save := func(body string) {
		openEditor(terminal)
		terminal.Send(body + support.KeyCtrlS)
		saved++
		p.WaitComments(t, fmt.Sprintf("%d comments", saved), func(c []support.Comment) bool { return len(c) == saved })
		terminal.WaitFor("the saved comment instead of the editor", func(s support.Screen) bool { return closed(s) && s.Contains(body) })
	}

	focusDiff(terminal)
	moveTo(terminal, leaf(40))
	terminal.Send("V" + strings.Repeat(support.KeyDown, 4))
	save("Extended down.")
	moveTo(terminal, leaf(54))
	terminal.Send("V" + strings.Repeat(support.KeyUp, 4))
	save("Extended up.")

	terminal.Send("j")
	terminal.WaitFor("the second file", func(s support.Screen) bool { return s.Contains(before) && s.Contains(after) })
	terminal.Send("s")
	terminal.WaitFor("the old and new text on one row", func(s support.Screen) bool {
		left, foundLeft := s.Find(before)
		right, foundRight := s.Find(after)
		return foundLeft && foundRight && left.Y == right.Y
	})
	press(terminal, support.KeyTab, "the heavy rule under Old", focused("Old", "New"))
	moveTo(terminal, before)
	save("On the old side.")
	terminal.Send(support.KeyTab)
	terminal.WaitFor("the heavy rule under New after Tab", focused("New", "Old"))
	moveTo(terminal, after)
	save("On the new side.")

	checkComments(t, p.Comments(t),
		support.Comment{Body: "Extended down.", Target: support.Target{Kind: "range", Path: "tea.txt", Side: "new", Start: 40, End: 44}},
		support.Comment{Body: "Extended up.", Target: support.Target{Kind: "range", Path: "tea.txt", Side: "new", Start: 50, End: 54}},
		support.Comment{Body: "On the old side.", Target: onLine("urn.txt", "old", 10)},
		support.Comment{Body: "On the new side.", Target: onLine("urn.txt", "new", 12)})
}

func leaf(n int) string { return fmt.Sprintf("leaf %02d", n) }

func writeLeaves(w *support.World) {
	var text strings.Builder
	for n := range 60 {
		text.WriteString(leaf(n+1) + "\n")
	}
	w.Write("tea.txt", text.String())
}

func newFileWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.Write("cup.txt", "porcelain\n")
	w.Commit("base")
	writeLeaves(w)
	return w
}

func review(t *testing.T, w *support.World, options support.TerminalOptions, args ...string) (*support.Process, *support.Terminal) {
	t.Helper()
	binary := support.BuildCurrent(t)
	p := w.Start(binary, append([]string{"uncommitted"}, args...)...)
	return p, w.StartTerminal(options, binary, "attach")
}

func onLine(path, side string, line int) support.Target {
	return support.Target{Kind: "line", Path: path, Side: side, Line: line}
}

// checkComments compares the comments in any order and without their IDs. A wanted comment without an
// author is a human's.
func checkComments(t *testing.T, got []support.Comment, want ...support.Comment) {
	t.Helper()
	sorted := func(comments []support.Comment) []support.Comment {
		out := slices.Clone(comments)
		for i := range out {
			out[i].ID = ""
			if out[i].Author == "" {
				out[i].Author = "human"
			}
		}
		slices.SortFunc(out, func(a, b support.Comment) int { return strings.Compare(a.Body, b.Body) })
		return out
	}
	if got, want := sorted(got), sorted(want); !slices.Equal(got, want) {
		t.Errorf("comments in GET /api/session:\n%+v\nwant:\n%+v", got, want)
	}
}

func bottomRow(s support.Screen) string {
	rows := s.Rows()
	return rows[len(rows)-1]
}

func editing(s support.Screen) bool { return strings.Contains(bottomRow(s), editorHint) }

// asking reports whether the bottom row offers y and n, the keys of a question.
func asking(s support.Screen) bool {
	hints := strings.Split(strings.TrimSpace(bottomRow(s)), "  ")
	offers := func(key string) bool {
		return slices.ContainsFunc(hints, func(hint string) bool { return strings.HasPrefix(hint, key+" ") })
	}
	return offers("y") && offers("n")
}

// closed reports whether neither an editor nor a question is open.
func closed(s support.Screen) bool {
	return strings.Contains(bottomRow(s), "? keys") && !editing(s) && !asking(s)
}

func ask(terminal *support.Terminal, key string) support.Screen {
	terminal.Send(key)
	return terminal.WaitFor(fmt.Sprintf("a question after %q", key), asking)
}

func openEditor(terminal *support.Terminal) {
	terminal.Send("c")
	terminal.WaitFor("an editor after c", editing)
}

func focusDiff(terminal *support.Terminal) {
	terminal.WaitFor("the list with the focus", func(s support.Screen) bool { return strings.Contains(bottomRow(s), "enter go to diff") })
	terminal.Send(support.KeyTab)
	terminal.WaitFor("the diff with the focus", func(s support.Screen) bool {
		return strings.Contains(bottomRow(s), "tab list") && strings.Contains(cursorRow(s), "leaf")
	})
}

func cursorRow(s support.Screen) string {
	_, row, _ := strings.Cut(s.String(), "▸")
	row, _, _ = strings.Cut(row, "\n")
	return row
}

func inOrder(texts ...string) func(support.Screen) bool {
	return func(s support.Screen) bool {
		above := -1
		for _, text := range texts {
			at, found := s.Find(text)
			if !found || at.Y <= above {
				return false
			}
			above = at.Y
		}
		return true
	}
}

// focused reports whether the rule under the title of the side named heavy is the heavy one.
func focused(heavy, light string) func(support.Screen) bool {
	return func(s support.Screen) bool { return s.Contains("━ "+heavy+" ━") && s.Contains("─ "+light+" ─") }
}

// press sends key until the screen meets condition, waiting for each press to change the screen.
func press(terminal *support.Terminal, key, what string, condition func(support.Screen) bool) {
	const limit = 100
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

// moveTo moves the cursor up or down to the row that holds text.
func moveTo(terminal *support.Terminal, text string) {
	reached := func(s support.Screen) bool { return strings.Contains(cursorRow(s), text) }
	key := support.KeyDown
	screen := terminal.WaitFor("a cursor and "+text, func(s support.Screen) bool { return s.Contains("▸") && s.Contains(text) })
	cursor, _ := screen.Find("▸")
	if target, _ := screen.Find(text); target.Y < cursor.Y {
		key = support.KeyUp
	}
	press(terminal, key, "the cursor at "+text, reached)
}
