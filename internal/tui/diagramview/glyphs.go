package diagramview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/rvw/internal/tui/cells"
)

// glyphs holds the characters of labels that consist of several code points. lines and the terminal split some of
// them differently, such as Devanagari syllables, so a layout gets one private-use code point for each. A
// character without a cell joins the one before it, or a space. Of several spaces only the last stays a space, and no
// other kind of space does, because lines makes one plain space of them where it wraps a label.
type glyphs struct {
	held  []string // by code point after firstGlyph
	meter cells.Meter
}

const firstGlyph rune = 0xf0000

func (g *glyphs) label(text string) string {
	var chars []string
	for cluster, width := range g.meter.Clusters(g.meter.Label(text)) {
		switch last := len(chars) - 1; {
		case width > 0:
			chars = append(chars, cluster)
		case last >= 0:
			chars[last] += cluster
		default:
			chars = append(chars, " "+cluster)
		}
	}
	out := make([]rune, len(chars))
	for i, char := range chars {
		r, size := utf8.DecodeRuneInString(char)
		breaks := char == " " && (i+1 == len(chars) || chars[i+1] != " ")
		if size < len(char) || r >= firstGlyph || unicode.IsSpace(r) && !breaks {
			r = firstGlyph + rune(len(g.held)) //nolint:gosec // the seed's limits keep the count far below the range
			g.held = append(g.held, char)
		}
		out[i] = r
	}
	return string(out)
}

func (g *glyphs) shown(cluster string) string {
	if r, _ := utf8.DecodeRuneInString(cluster); r >= firstGlyph {
		return g.held[r-firstGlyph]
	}
	return cluster
}

// line returns a line of a label as it is shown.
func (g *glyphs) line(text string) string {
	var out strings.Builder
	for _, r := range text {
		out.WriteString(g.shown(string(r)))
	}
	return out.String()
}

func (g *glyphs) width(cluster string) int { return g.meter.Width(g.shown(cluster)) }
