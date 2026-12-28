package tui

import (
	"slices"
	"strings"
	"testing"
)

var allModes = []mode{modeList, modeListGroup, modeDiff, modeOldSide, modeNewSide, modeCard, modeOldCard, modeSelecting,
	modeEditor, modeFinishSummary, modeFinishComments, modeFinishButtons, modeDeleteAllQuestion, modeDiscardQuestion,
	modeNotDelivered, modeLastWords, modeQuitQuestion, modeDropQuestion, modeDeleteQuestion, modeKeysWindow, modeChooser,
	modeNode, modeNodeWithoutFiles, modeDrawing, modeFiles, modePackage, modePackageWithoutFiles, modePackageDrawing, modeNeighbours, modeEarlier, modeOldEarlier, modeGap, modeOldGap, modeFilter,
	modeSearch, modeSymbols, modeNamesOnLine, modeCode, modeMoved, modeReport, modeChanges, modeDetails}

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

func TestCtrlCLeavesEveryModeButTheQuestions(t *testing.T) {
	t.Parallel()
	questions := []mode{modeQuitQuestion, modeDropQuestion, modeDeleteQuestion, modeDeleteAllQuestion, modeDiscardQuestion}
	for _, m := range allModes {
		got := resolve(m, everything, keyCtrlC)
		if leaves := got == actAskQuit || got == actQuit; leaves == slices.Contains(questions, m) {
			t.Errorf("ctrl+c in mode %d does %d", m, got)
		}
	}
}

func TestKeysWindowListsEveryKeyOnceForAPanel(t *testing.T) {
	t.Parallel()
	for _, shown := range []mode{modeList, modeDiff, modeCard, modeNode, modeDetails} {
		listed := map[string]bool{}
		for _, s := range sections(shown, everything) {
			inSection := map[string]bool{}
			for _, e := range s.keys {
				listed[e.name] = true
				if row := e.name + " " + e.help; inSection[row] {
					t.Errorf("mode %d: section %q lists %q twice", shown, s.title, row)
				} else {
					inSection[row] = true
				}
			}
		}
		for _, m := range allModes {
			for _, e := range available(m, everything) {
				if m != modeNotDelivered && m != modeMoved && m != modeFiles && m != modeKeysWindow && !listed[e.name] {
					t.Errorf("mode %d: the keys window leaves out %q of mode %d", shown, e.name, m)
				}
			}
		}
	}
}
