package palette_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/palette"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

var files = []reviewapi.File{
	{Status: reviewapi.FileModified, OldPath: "a.go", NewPath: "a.go"},
	{Status: reviewapi.FileRenamed, OldPath: "old/b.go", NewPath: "new/b.go"},
	{Status: reviewapi.FileDeleted, OldPath: "gone.go"},
}

func opened(shown int) *palette.Model {
	return palette.New(files, shown, reviewapi.SearchLimits{MinChars: 2, MaxBytes: 8})
}

func typeText(m *palette.Model, text string) {
	for _, r := range text {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func screen(m *palette.Model, width, height int) string {
	m.Resize(cells.Meter{}, width, height)
	return ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark)))
}

func TestTextSaysWhatToAskFor(t *testing.T) {
	tests := []struct {
		text, want, shows string
		ask               palette.Ask
	}{
		{"", "", "Files", palette.AskFiles},
		{"b.go", "b.go", "Files", palette.AskFiles},
		{"b.go:12", "b.go", "Go to line 12 of a file", palette.AskFiles},
		{"a:b:7", "a:b", "Go to line 7 of a file", palette.AskFiles},
		{"b.go:0", "b.go:0", "Files", palette.AskFiles},
		{"b.go:99999999999999999999", "b.go:99999999999999999999", "Files", palette.AskFiles},
		{":7", "", "Go to line 7 of the shown file", palette.AskNothing},
		{"#ab", "ab", "Searching…", palette.AskContent},
		{"#ab:7", "ab:7", "Search file contents", palette.AskContent},
		{"#é", "", "Type at least 2 characters", palette.AskNothing},
		{"#éééé", "éééé", "Searching…", palette.AskContent},
		{"#ééééa", "", "Search text is longer than 8 bytes", palette.AskNothing},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			m := opened(0)
			typeText(m, tt.text)
			if ask, with := m.Request(); ask != tt.ask || with != tt.want {
				t.Errorf("Request = %v %q, want %v %q", ask, with, tt.ask, tt.want)
			}
			if got := screen(m, 60, 8); !strings.Contains(got, tt.shows) {
				t.Errorf("no %q in\n%s", tt.shows, got)
			}
		})
	}
}

func TestChoosingAFile(t *testing.T) {
	m := opened(-1)
	typeText(m, "b:12")
	m.ShowFiles([]reviewapi.RankedFile{{File: 1, Ranges: [][2]int{{4, 5}}}, {File: 0}})
	got, ok := m.Choose()
	if want := (palette.Target{File: 1, Line: 12}); !ok || got != want {
		t.Errorf("Choose = %v, %v, want %v", got, ok, want)
	}
	m.Move(1)
	if got, _ := m.Choose(); got.File != 0 {
		t.Errorf("after Move, Choose = %v, want file 0", got)
	}
	if text := screen(m, 60, 8); !strings.Contains(text, "new/b.go ← old/b.go") || !strings.Contains(text, "▸ a.go") {
		t.Errorf("the files are not shown with the cursor on the second:\n%s", text)
	}
}

func TestChoosingBeforeTheReplyOpensItsFirstFile(t *testing.T) {
	m := opened(-1)
	typeText(m, "b")
	if _, ok := m.Choose(); ok {
		t.Fatal("chose a file before the reply")
	}
	if got, ok := m.ShowFiles([]reviewapi.RankedFile{{File: 2}}); !ok || got.File != 2 {
		t.Errorf("ShowFiles = %v, %v, want file 2", got, ok)
	}
	typeText(m, "x")
	if _, ok := m.ShowFiles([]reviewapi.RankedFile{{File: 2}}); ok {
		t.Error("a reply opened a file that was not chosen")
	}
}

func TestEarlierFilesStayUntilTheReply(t *testing.T) {
	m := opened(-1)
	m.ShowFiles([]reviewapi.RankedFile{{File: 2}})
	typeText(m, "g")
	if got := screen(m, 60, 8); !strings.Contains(got, "gone.go") {
		t.Errorf("the files went away before the next ones came:\n%s", got)
	}
	m.ShowFiles(nil)
	if got := screen(m, 60, 8); strings.Contains(got, "gone.go") || !strings.Contains(got, "No matching files") {
		t.Errorf("want no files and a note:\n%s", got)
	}
}

func TestShownLineNeedsAShownFile(t *testing.T) {
	for shown, want := range map[int]bool{0: true, 2: true, -1: false} {
		m := opened(shown)
		typeText(m, ":9")
		got, ok := m.Choose()
		if ok != want || ok && got != (palette.Target{File: shown, Line: 9, Old: files[shown].Status == reviewapi.FileDeleted}) {
			t.Errorf("with shown file %d: Choose = %v, %v", shown, got, ok)
		}
	}
}

func TestMatchesNameTheirLine(t *testing.T) {
	m := opened(-1)
	typeText(m, "#need")
	m.ShowMatches(reviewapi.SearchResult{Truncated: true, Matches: []reviewapi.SearchMatch{
		{File: 0, Side: reviewapi.New, Line: 3, Before: "\t\tx := ", Match: "need", After: "le"},
		{File: 2, Side: reviewapi.Old, Line: 140, Before: "cut ", Match: "need", After: " cut", CutStart: true, CutEnd: true},
	}})
	got := screen(m, 70, 8)
	for _, want := range []string{"2 matches. Search stopped early", "▸ a.go:3  x := needle", "gone.go:140  …cut need cut…"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	m.Move(1)
	if to, ok := m.Choose(); !ok || to != (palette.Target{File: 2, Line: 140, Old: true}) {
		t.Errorf("Choose = %v, %v", to, ok)
	}
	if narrow := screen(m, 20, 8); !strings.Contains(narrow, "…ne.go:140") {
		t.Errorf("a narrow window lost the line number:\n%s", narrow)
	}
}

func TestViewFillsItsSize(t *testing.T) {
	m := opened(-1)
	many := make([]reviewapi.RankedFile, 50)
	m.ShowFiles(many)
	m.Move(49)
	for _, size := range [][2]int{{36, 6}, {80, 20}} {
		lines := strings.Split(screen(m, size[0], size[1]), "\n")
		if len(lines) != size[1] {
			t.Errorf("%d lines, want %d", len(lines), size[1])
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w != size[0] {
				t.Errorf("line %q is %d cells, want %d", l, w, size[0])
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "▸") {
			t.Error("the cursor is not on the screen")
		}
	}
	if !m.Click(2) {
		t.Error("no result on the first line below the head")
	}
	if m.Click(1) {
		t.Error("a click above the results found one")
	}
}
