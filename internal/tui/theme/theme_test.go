package theme_test

import (
	"image/color"
	"math"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// luminance is the relative luminance of https://www.w3.org/TR/WCAG22/#dfn-relative-luminance.
func luminance(c color.Color) float64 {
	linear := func(channel uint32) float64 {
		v := float64(channel) / 0xffff
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b, _ := c.RGBA()
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// contrast is the ratio of https://www.w3.org/TR/WCAG22/#dfn-contrast-ratio.
func contrast(a, b color.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func orOwn(c, own color.Color) color.Color {
	if _, none := c.(lipgloss.NoColor); none {
		return own
	}
	return c
}

func TestTextIsReadable(t *testing.T) {
	t.Parallel()
	const least = 4.5
	for name, terminal := range map[string]struct {
		text, background color.Color
		palette          theme.Palette
	}{
		"dark":  {text: color.White, background: color.Black, palette: theme.Dark},
		"light": {text: color.Black, background: color.White, palette: theme.Light},
	} {
		th := theme.New(cells.Meter{}, terminal.palette)
		check := func(what string, s lipgloss.Style) {
			got := contrast(orOwn(s.GetForeground(), terminal.text), orOwn(s.GetBackground(), terminal.background))
			if got < least {
				t.Errorf("%s: the contrast of %s is %.2f, want at least %.1f", name, what, got, least)
			}
		}
		for _, cursor := range []theme.Cursor{theme.CursorNone, theme.CursorActive} {
			for role, style := range map[string]lipgloss.Style{
				"text": th.Text, "quiet text": th.Quiet, "a hunk": th.Hunk, "added lines": th.Plus, "deleted lines": th.Minus,
			} {
				check(role, th.Row(cursor, style))
			}
			for change, line := range map[theme.Change]string{
				theme.Unchanged: "an unchanged line", theme.Added: "an added line", theme.Deleted: "a deleted line",
				theme.SplitAdded: "a split addition", theme.SplitDeleted: "a split deletion",
				theme.ModifiedOld: "a modified old line", theme.ModifiedNew: "a modified new line",
			} {
				check("the number of "+line, th.Gutter(cursor, change))
				check("a changed word of "+line, th.Word(cursor, change))
				for _, class := range []highlight.Class{
					"", highlight.ClassKeyword, highlight.ClassOperator, highlight.ClassString, highlight.ClassComment,
					highlight.ClassNumber, highlight.ClassFunction, highlight.ClassType,
				} {
					check(string(class)+" text in "+line, th.Code(cursor, change, class))
				}
			}
		}
	}
}

func TestSplitColours(t *testing.T) {
	t.Parallel()
	for _, p := range []theme.Palette{theme.Dark, theme.Light} {
		th := theme.New(cells.Meter{}, p)
		bg := func(c theme.Change) color.Color { return th.Line(theme.CursorNone, c).GetBackground() }
		word := func(c theme.Change) color.Color { return th.Word(theme.CursorNone, c).GetBackground() }
		if bg(theme.ModifiedOld) != bg(theme.ModifiedNew) || bg(theme.ModifiedOld) == bg(theme.SplitDeleted) || bg(theme.ModifiedNew) == bg(theme.SplitAdded) {
			t.Errorf("palette %v: paired edits need the same background, distinct from a deletion or addition", p)
		}
		if word(theme.ModifiedOld) != word(theme.ModifiedNew) || word(theme.ModifiedOld) == bg(theme.ModifiedOld) {
			t.Errorf("palette %v: paired edits need the same word highlight, distinct from the line", p)
		}
		for _, change := range []theme.Change{theme.ModifiedOld, theme.ModifiedNew, theme.SplitAdded, theme.SplitDeleted} {
			if th.Gutter(theme.CursorNone, change).GetBackground() != bg(change) {
				t.Errorf("palette %v: gutter and code differ for change %v", p, change)
			}
		}
		if got := contrast(word(theme.ModifiedOld), bg(theme.ModifiedOld)); got < 1.7 {
			t.Errorf("palette %v: the contrast of a changed word with its line is %.2f, want at least 1.7", p, got)
		}
	}
}

func TestSplitWithoutColour(t *testing.T) {
	t.Parallel()
	th := theme.New(cells.Meter{}, theme.NoColor)
	for change, sign := range map[theme.Change]string{
		theme.ModifiedOld: "-", theme.ModifiedNew: "+", theme.SplitAdded: "+", theme.SplitDeleted: "-",
	} {
		if change.Sign() != sign {
			t.Errorf("change %v: sign %q, want %q", change, change.Sign(), sign)
		}
		if !th.Word(theme.CursorNone, change).GetUnderline() {
			t.Errorf("change %v: changed words need an underline without colour", change)
		}
	}
}

func TestConnectorsShowOnTheTerminalBackground(t *testing.T) {
	t.Parallel()
	const least = 3
	for name, terminal := range map[string]struct {
		background color.Color
		palette    theme.Palette
	}{"dark": {color.Black, theme.Dark}, "light": {color.White, theme.Light}} {
		th := theme.New(cells.Meter{}, terminal.palette)
		for _, change := range []theme.Change{theme.ModifiedOld, theme.ModifiedNew, theme.SplitAdded, theme.SplitDeleted} {
			if got := contrast(th.Connector(change), terminal.background); got < least {
				t.Errorf("%s: the contrast of connector %d is %.2f, want at least %d", name, change, got, least)
			}
		}
	}
}
