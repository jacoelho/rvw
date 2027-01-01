package diffview_test

import (
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

func BenchmarkDocument(b *testing.B) {
	var blocks []reviewapi.Block
	old, newLine := 0, 0
	for k := range 800 {
		var context, changes reviewapi.Block
		for range 2 {
			old++
			newLine++
			context.Context = append(context.Context, reviewapi.Line{Old: old, New: newLine, Text: "    return result, nil"})
		}
		for i := range 13 {
			var pair reviewapi.ChangeRow
			if i < 8 || k%2 == 0 {
				old++
				pair.Old = &reviewapi.Line{Old: old, Text: "    before := document.Line(index)"}
			}
			if i < 8 || k%2 == 1 {
				newLine++
				pair.New = &reviewapi.Line{New: newLine, Text: "    after := document.Line(index)"}
			}
			if i < 8 {
				pair.Old.Words = []worddiff.Range{{4, 10}}
				pair.New.Words = []worddiff.Range{{4, 9}}
			}
			changes.Changes = append(changes.Changes, pair)
		}
		blocks = append(blocks, context, changes)
	}
	d := reviewapi.FileDiff{Kind: reviewapi.KindText, Old: reviewapi.FileSide{Lines: old}, New: reviewapi.FileSide{Lines: newLine}, Hunks: []reviewapi.Hunk{{Blocks: blocks}}}
	t := theme.New(cells.Meter{}, theme.Dark)
	for _, mode := range []string{"Unified", "Split"} {
		b.Run(mode, func(b *testing.B) {
			var m diffview.Model
			m.Resize(cells.Meter{}, 146, 40)
			if mode == "Split" {
				m.ToggleSplit()
			}
			b.Run("Layout", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					m.Show(reviewapi.File{}, d)
				}
			})
			m.Show(reviewapi.File{}, d)
			m.GoTo(diffview.Lines{Side: diffview.New, Start: 5000})
			b.Run("Frame", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					m.View(t, theme.CursorActive, "")
				}
			})
			for _, move := range []struct {
				name string
				rows int
			}{{"Scroll", 1}, {"Page", 60}} {
				b.Run(move.name, func(b *testing.B) {
					b.ReportAllocs()
					step := move.rows
					for b.Loop() {
						m.Scroll(step)
						m.View(t, theme.CursorActive, "")
						step = -step
					}
				})
			}
		})
	}
}
