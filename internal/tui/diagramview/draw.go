package diagramview

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"tuios.dev/sketch"
	"tuios.dev/sketch/text"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// maxSource is the longest flowchart text a diagram can make: 60 nodes and 150 edges whose labels hold 100
// bytes (REQ-CMT-017), each at most 17 characters as entities, and room for the syntax around them.
const maxSource = 400_000

// draw returns the lines of a drawing at its full size.
func draw(d reviewapi.Diagram) ([]string, error) {
	parsed, err := sketch.Parse(flowchart(d), sketch.ParseOptions{Limit: maxSource})
	if err != nil {
		return nil, err
	}
	lines, err := text.Draw(parsed, text.Options{})
	if errors.Is(err, text.ErrTooLarge) {
		return nil, errors.New("it is too large")
	}
	return lines, err
}

// flowchart writes d as a Mermaid flowchart. Every character of a label is an entity, so no text of the
// agent is read as syntax.
func flowchart(d reviewapi.Diagram) string {
	var out strings.Builder
	out.WriteString("flowchart LR\n")
	for i, n := range d.Nodes {
		fmt.Fprintf(&out, " n%d[\"%s\"]\n", i, entities(marked(n.Change, n.Label)))
	}
	for _, e := range d.Edges {
		label := marked(e.Change, e.Label)
		if label != "" {
			label = "|\"" + entities(label) + "\"|"
		}
		arrow := "-->"
		if e.Change == removed {
			arrow = "-.->"
		}
		fmt.Fprintf(&out, " n%d %s%s n%d\n", e.From, arrow, label, e.To)
	}
	return out.String()
}

func marked(change, label string) string { return strings.TrimSpace(sign(change) + " " + label) }

func entities(label string) string {
	var out strings.Builder
	for _, r := range (cells.Meter{}).Label(label) {
		fmt.Fprintf(&out, "#%d;", r)
	}
	return out.String()
}

func signStyle(t theme.Theme, sign string) lipgloss.Style {
	switch sign {
	case "+":
		return t.Plus
	case "-":
		return t.Minus
	case "~":
		return t.Changed
	}
	return t.Text
}

// FileCount is a number of files in words.
func FileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}
