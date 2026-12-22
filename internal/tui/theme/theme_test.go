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
			text := luminance(orOwn(s.GetForeground(), terminal.text))
			background := luminance(orOwn(s.GetBackground(), terminal.background))
			contrast := (max(text, background) + 0.05) / (min(text, background) + 0.05)
			if contrast < least {
				t.Errorf("%s: the contrast of %s is %.2f, want at least %.1f", name, what, contrast, least)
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
