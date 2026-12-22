package tui

import (
	"strings"
	"testing"
)

var allModes = []mode{modeList, modeListGroup, modeDiff, modeOldSide, modeNewSide, modeCard, modeOldCard, modeSelecting,
	modeEditor, modeFinishSummary, modeFinishComments, modeFinishButtons, modeDeleteAllQuestion, modeDiscardQuestion,
	modeNotDelivered, modeLastWords, modeQuitQuestion, modeDropQuestion, modeDeleteQuestion, modeKeysWindow, modeChooser,
	modeNode, modeNodeWithoutFiles, modeDrawing, modeNodeFiles}

const everything = ^content(0)

func TestEachKeyHasOneMeaningInAMode(t *testing.T) {
	t.Parallel()
	for _, m := range allModes {
		seen := map[string]string{}
		for _, e := range available(m, everything) {
			for _, b := range e.bindings {
				if other, ok := seen[b.key]; ok {
					t.Errorf("mode %d: %q is both %q and %q", m, b.key, other, e.help)
				}
				seen[b.key] = e.help
			}
		}
	}
}

func TestHintsAreDroppedWholeAndKeepTheKeysHint(t *testing.T) {
	t.Parallel()
	for _, m := range allModes {
		whole := map[string]bool{}
		for part := range strings.SplitSeq(hints(m, everything, 1000), "  ") {
			whole[part] = true
		}
		for width := 12; width < 100; width++ {
			row := hints(m, everything, width)
			if n := len([]rune(row)); n > width {
				t.Errorf("mode %d: %d cells in a row of %d: %q", m, n, width, row)
			}
			for part := range strings.SplitSeq(row, "  ") {
				if part != "" && !whole[part] {
					t.Errorf("mode %d at %d cells shows the cut hint %q", m, width, part)
				}
			}
			if !m.alone() && !strings.HasSuffix(row, "? keys") {
				t.Errorf("mode %d at %d cells has no keys hint: %q", m, width, row)
			}
		}
	}
}

func TestEnterDoesNotAnswerTheQuitQuestion(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]action{"enter": actNone, "y": actQuit, "n": actClose, "esc": actClose, "j": actNone} {
		if got := resolve(modeQuitQuestion, everything, key); got != want {
			t.Errorf("%q in the quit question does %d, want %d", key, got, want)
		}
	}
}
