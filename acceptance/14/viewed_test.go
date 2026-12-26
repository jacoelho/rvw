//go:build darwin

// Package viewed_test checks that a refresh shows only what changed since the human viewed a file.
package viewed_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	firstEdit  = "porcelain"
	secondEdit = "enamel"
)

func TestRefreshShowsWhatChangedSinceTheFileWasViewed(t *testing.T) {
	t.Parallel()
	w := support.NewWorld(t)
	w.Write("cup.txt", shelf(nil))
	w.Write("tea.txt", "green\n")
	w.Commit("base")
	w.Write("cup.txt", shelf(map[int]string{5: firstEdit}))
	w.Write("tea.txt", "green\nblack\n")
	binary := support.BuildCurrent(t)
	w.Start(binary, "uncommitted")
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")

	terminal.WaitFor("the diff of cup.txt", support.ShowsAll(firstEdit))
	terminal.Send("v")
	terminal.WaitFor("the diff of tea.txt after cup.txt is viewed", support.ShowsAll("black", "1/2 viewed"))
	terminal.Send("v")
	terminal.WaitFor("both files viewed", support.ShowsAll("2/2 viewed"))

	w.Write("cup.txt", shelf(map[int]string{5: firstEdit, 50: secondEdit}))
	terminal.Send("r")
	terminal.WaitFor("cup.txt alone not viewed after the refresh", support.ShowsAll("1/2 viewed"))
	terminal.Send("k")
	terminal.WaitFor("the second edit alone", func(s support.Screen) bool {
		return s.Contains(secondEdit) && !s.Contains(firstEdit)
	})

	terminal.Send("v")
	screen := terminal.WaitFor("both files viewed again", support.ShowsAll("2/2 viewed"))
	if !screen.Contains(secondEdit) || screen.Contains(firstEdit) {
		t.Errorf("marking the file viewed changed its diff:\n%s", screen)
	}

	terminal.Send("a")
	terminal.WaitFor("both edits under all changes", support.ShowsAll(firstEdit, secondEdit))
}

func shelf(replaced map[int]string) string {
	var text strings.Builder
	for line := range 60 {
		if edit, found := replaced[line]; found {
			text.WriteString(edit + "\n")
			continue
		}
		fmt.Fprintf(&text, "plate %02d\n", line)
	}
	return text.String()
}
