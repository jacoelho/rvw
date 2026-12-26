package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
)

func fileRow(key, label string, file int) reviewapi.ArrangementRow {
	return reviewapi.ArrangementRow{Kind: reviewapi.ArrangementFile, Key: key, Label: label, File: &file}
}

func review(generation uint64, paths ...string) reviewLoaded {
	msg := reviewLoaded{order: reviewapi.OrderAgent, session: reviewapi.Session{Source: "last commit", Generation: generation, StatusIntervalMs: 5000}}
	for i, p := range paths {
		msg.session.Files = append(msg.session.Files, reviewapi.File{Status: reviewapi.FileModified, OldPath: p, NewPath: p, Commentable: true})
		msg.arrangement.Rows = append(msg.arrangement.Rows, fileRow("f:"+p, p, i))
	}
	return msg
}

func diffOf(text string) reviewapi.FileDiff {
	return reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{
		Header: "@@ -1 +1 @@", Blocks: []reviewapi.Block{{Add: []reviewapi.Line{{New: 1, Text: text}}}},
	}}}
}

// started returns a root that shows the files. Its commands are never run, so nothing connects.
func started(t *testing.T, width, height int, paths ...string) *root {
	t.Helper()
	client, err := reviewclient.New("http://127.0.0.1:1/#token=x")
	if err != nil {
		t.Fatal(err)
	}
	m := newRoot(t.Context(), client)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.Update(review(1, paths...))
	return m
}

func press(m *root, keys ...rune) {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: k}
		if unicode.IsPrint(k) {
			msg.Text = string(k)
		}
		m.Update(msg)
	}
}

func TestFrameFillsTheTerminalAtEverySize(t *testing.T) {
	t.Parallel()
	wide := string([]rune{0x65e5, 0x672c, 0x8a9e})
	for width := minWidth; width <= 140; width++ {
		for _, height := range []int{minHeight, 24} {
			m := started(t, width, height, "a.go", "a/long/path/to/"+strings.Repeat(wide, 20)+".go")
			m.Update(fileLoaded{request: m.fileRead.number, diff: diffOf(strings.Repeat(wide, 60))})
			for _, keys := range []string{"", "?", "\x1b", "q", "nCa", "\x1b", "n\x1by"} {
				press(m, []rune(keys)...)
				lines := strings.Split(ansi.Strip(m.frame()), "\n")
				if len(lines) != height {
					t.Fatalf("%dx%d after %q: %d lines", width, height, keys, len(lines))
				}
				for i, l := range lines {
					if got := ansi.StringWidthWc(l); got != width {
						t.Fatalf("%dx%d after %q: line %d takes %d cells: %q", width, height, keys, i, got, l)
					}
				}
			}
		}
	}
}

func TestLateReplyOfAnotherFileChangesNothing(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	first := m.fileRead.number
	press(m, 'j')
	m.Update(fileLoaded{request: m.fileRead.number, diff: diffOf("second")})
	m.Update(fileLoaded{request: first, diff: diffOf("first")})
	if screen := m.frame(); !strings.Contains(screen, "second") || strings.Contains(screen, "first") {
		t.Errorf("after the late reply the screen is\n%s", screen)
	}
}

func TestSlowFileShowsLoading(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	m.Update(fileLoaded{request: m.fileRead.number, diff: diffOf("first")})
	press(m, 'j')
	if screen := m.frame(); !strings.Contains(screen, "first") {
		t.Errorf("the previous file went before the next one was slow:\n%s", screen)
	}
	m.Update(loadingShown{request: m.fileRead.number})
	if screen := m.frame(); !strings.Contains(screen, "Loading…") || strings.Contains(screen, "first") {
		t.Errorf("a slow file shows\n%s", screen)
	}
}

func TestNewSnapshotKeepsTheShownFile(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	press(m, 'j')
	m.Update(review(2, "0.go", "a.go", "b.go"))
	if m.wanted != 2 {
		t.Errorf("after the new snapshot file %d is wanted, want b.go at 2", m.wanted)
	}
}

func TestEndOfTheReviewEndsTheProgram(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	_, cmd := m.Update(holdEnded{reviewclient.ErrEnded})
	if cmd == nil {
		t.Fatal("the program goes on after the review ended")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok || !errors.Is(m.failure, reviewclient.ErrEnded) {
		t.Errorf("the end of the review gave %v", m.failure)
	}
}

func TestFailedStartIsReported(t *testing.T) {
	t.Parallel()
	client, err := reviewclient.New("http://127.0.0.1:1/#token=x")
	if err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken")
	m := newRoot(context.Background(), client)
	if _, cmd := m.Update(reviewLoaded{err: broken}); cmd == nil || !errors.Is(m.failure, broken) {
		t.Errorf("a failed start leaves %v", m.failure)
	}
}

func TestDialogOverTheHeaderLeavesNoPartsOfIt(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 20, "a.go")
	press(m, '?')
	first, _, _ := strings.Cut(shownText(m), "\n")
	if strings.Contains(first, "viewed") || !strings.Contains(first, " of ") {
		t.Errorf("the first row is %q, want the window's title with the lines shown and nothing beside it", first)
	}
}

func TestHeaderShowsTotalsAndHiddenWhitespace(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 20, "a.go", "b.go")
	lacks(t, m, "a review whose lines are not counted", "+5 -3")
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 1, CountsDone: true, Counts: []reviewapi.FileCount{
		{I: 0, Added: 4, Deleted: 1}, {I: 1, Added: 1, Deleted: 2},
	}}})
	has(t, m, "a counted review", "+5 -3")
	m.Update(whitespaceSaved{generation: 1, hide: true})
	press(m, 'j')
	has(t, m, "whitespace hidden, after another key", "whitespace hidden")
}

func TestQuestionNamesItsAnswersInTheBox(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	press(m, 'q')
	has(t, m, "the quit question", "│ "+hints(m.mode(), m.has(), askWidth))
}

func TestOrderChosenDuringAReloadIsLoaded(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	m.reload(m.loadReview)
	press(m, 't')
	m.Update(review(2, "a.go", "b.go"))
	if !m.rowsRead.waiting {
		t.Error("the rows of the chosen order are not requested")
	}
}
