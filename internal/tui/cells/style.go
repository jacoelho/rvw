package cells

import (
	"image/color"

	"github.com/charmbracelet/x/ansi"
)

// Style is how text is drawn. The zero value is the terminal's own way.
type Style struct {
	Foreground, Background color.Color // nil for the terminal's own
	Bold, Faint, Underline bool
}

// Render returns text of one line with the escape sequences of the style around it.
func (s Style) Render(text string) string {
	if text == "" || s == (Style{}) {
		return text
	}
	var out ansi.Style
	if s.Bold {
		out = out.Bold()
	}
	if s.Faint {
		out = out.Faint()
	}
	if s.Underline {
		out = out.Underline(true)
	}
	if s.Foreground != nil {
		out = out.ForegroundColor(s.Foreground)
	}
	if s.Background != nil {
		out = out.BackgroundColor(s.Background)
	}
	return out.Styled(text)
}
