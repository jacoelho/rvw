package cells_test

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
)

func line(m cells.Meter, offset, width int, texts ...string) string {
	runs := make([]cells.Run, len(texts))
	for i, s := range texts {
		runs[i] = cells.Run{Text: s, Style: lipgloss.NewStyle()}
	}
	return m.Line(runs, offset, width, lipgloss.NewStyle())
}

func TestLineDrawsExactlyTheWindow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		texts         []string
		want          string
		offset, width int
	}{
		"short":                 {[]string{"ab"}, "ab  ", 0, 4},
		"long":                  {[]string{"abcdef"}, "abcd", 0, 4},
		"scrolled":              {[]string{"abc", "def"}, "cdef", 2, 4},
		"past the end":          {[]string{"ab"}, "    ", 9, 4},
		"tab stops":             {[]string{"a\tb"}, "a   b ", 0, 6},
		"tab across runs":       {[]string{"ab", "\tc"}, "ab  c ", 0, 6},
		"tab cut by the window": {[]string{"\tb"}, "  b", 2, 3},
		"wide":                  {[]string{"\u65e5\u672c"}, "\u65e5\u672c", 0, 4},
		"wide cut on the right": {[]string{"\u65e5\u672c"}, "\u65e5 ", 0, 3},
		"wide cut on the left":  {[]string{"\u65e5\u672c"}, " \u672c", 1, 3},
		"escape sequence":       {[]string{"\x1b]0;x\a"}, "<U+001B>]0;x<U+0007>", 0, 20},
		"mark across runs":      {[]string{"a\r", "b"}, "a<U+000D>b", 0, 10},
		"final carriage return": {[]string{"ab\r"}, "ab ", 0, 3},
		"combining character":   {[]string{"e\u0301x"}, "e\u0301x ", 0, 3},
		"empty":                 {nil, "   ", 0, 3},
	} {
		if got := line(cells.Meter{}, c.offset, c.width, c.texts...); got != c.want {
			t.Errorf("%s: %+q; want %+q", name, got, c.want)
		}
	}
}

func TestLineWidthIsWhatLineNeeds(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{"": 0, "ab": 2, "ab\r": 2, "a\tb": 5, "日本": 4, "\x1b": len("<U+001B>")} {
		if got := (cells.Meter{}).LineWidth(text); got != want {
			t.Errorf("LineWidth(%+q) = %d, want %d", text, got, want)
		}
	}
}

func TestGraphemeMeterDrawsAnEmojiSequenceAsOneCharacter(t *testing.T) {
	t.Parallel()
	const technician = "👩\u200d💻"
	if got, want := line(cells.GraphemeMeter(), 0, 3, technician), technician+" "; got != want {
		t.Errorf("Line = %+q; want %+q", got, want)
	}
}

func TestFit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text, want string
		width      int
	}{
		"padded":           {"ab", "ab  ", 4},
		"exact":            {"abcd", "abcd", 4},
		"cut":              {"abcde", "abc…", 4},
		"wide cut":         {"\u65e5\u672c\u8a9e", "\u65e5 …", 4},
		"no room":          {"ab", "", 0},
		"line end in path": {"a\nb", "a b", 3},
		"escape":           {"\x1b[2J", "<U+001B>[2J", 11},
	} {
		if got := (cells.Meter{}).Fit(c.text, c.width); got != c.want {
			t.Errorf("%s: %+q; want %+q", name, got, c.want)
		}
	}
}

func TestOverlaySplitsAWideCharacter(t *testing.T) {
	t.Parallel()
	wide := string([]rune{0x65e5, 0x672c, 0x8a9e})
	if got, want := ansi.Strip((cells.Meter{}).Overlay(wide, "XX", 1, 0)), " XX "+string(rune(0x8a9e)); got != want {
		t.Errorf("Overlay = %+q; want %+q", got, want)
	}
}

func TestOverlayKeepsWhatIsAround(t *testing.T) {
	t.Parallel()
	base := strings.Join([]string{"aaaaa", "bbbbb", "ccccc"}, "\n")
	got := ansi.Strip((cells.Meter{}).Overlay(base, "XX\nYY", 1, 1))
	if want := "aaaaa\nbXXbb\ncYYcc"; got != want {
		t.Errorf("Overlay = %q; want %q", got, want)
	}
}

func TestWrapBreaksAfterSpaces(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, text string
		want       []string
	}{
		{"nothing", "", []string{""}},
		{"a full line", "one two", []string{"one two"}},
		{"words", "one two three", []string{"one two", "three"}},
		{"a long word", "abcdefghij kl", []string{"abcdefg", "hij kl"}},
		{"spaces at the start", "  one two", []string{"  one", "two"}},
		{"line ends", "a\r\n\nb\r", []string{"a", "", "b"}},
		{"a tab", "a\tbcd", []string{"a", "bcd"}},
		{"wide characters", "世界世界", []string{"世界世", "界"}},
		{"a control character", "\x1bab", []string{"<U+001B>", "ab"}},
	} {
		if got := (cells.Meter{}).Wrap(tt.text, 7); !slices.Equal(got, tt.want) {
			t.Errorf("%s: Wrap(%q) = %q, want %q", tt.name, tt.text, got, tt.want)
		}
	}
}
