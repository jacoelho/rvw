package tui

import (
	"image"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func withPictures(t *testing.T, width int) *root {
	t.Helper()
	m := startedWithDiagrams(t, width)
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 8, CellHeight: 16})
	arrange(m)
	return m
}

func TestDiagramIsAPictureWhereTheTerminalShowsPictures(t *testing.T) {
	t.Parallel()
	m := withPictures(t, 120)
	images := visible(m)
	if len(images) == 0 || strings.Contains(m.View().Content, "┌") {
		t.Fatalf("a terminal with pictures gets %d of them and\n%s", len(images), shownText(m))
	}
	panel := image.Rect(listWidth+1, panelTop, 120, 19)
	for _, im := range images {
		if im.Clip == nil || !im.Clip.In(panel) {
			t.Errorf("a picture is clipped to %v, want it within the panel %v", im.Clip, panel)
		}
	}
	for _, protocol := range []tea.ImageProtocol{
		tea.ImageProtocolHalfBlocks, tea.ImageProtocolSixel, tea.ImageProtocolITerm2,
	} {
		m := withPictures(t, 120)
		m.Update(tea.ImageSupportMsg{Protocol: protocol, CellWidth: 8, CellHeight: 16})
		if got := shownText(m); len(m.View().Images) != 0 || !strings.Contains(got, "One") || !strings.Contains(got, "┏") {
			t.Errorf("a terminal with %v gets %d pictures and\n%s", protocol, len(m.View().Images), got)
		}
	}
}

func visible(m *root) []tea.Image {
	return slices.DeleteFunc(m.View().Images, func(im tea.Image) bool { return im.Clip != nil && im.Clip.Empty() })
}

func TestTerminalKeepsThePicturesUnderADialog(t *testing.T) {
	t.Parallel()
	m := withPictures(t, 120)
	before := m.View().Images
	press(m, '?')
	same := func(a, b tea.Image) bool { return a.Image == b.Image && a.Width == b.Width && a.Height == b.Height }
	if under := m.View().Images; !slices.EqualFunc(before, under, same) {
		t.Errorf("a window with the keys changes the pictures from %d to %d, so the terminal gets them again", len(before), len(under))
	}
}

func TestPictureIsShownOnlyWhereItsPanelIs(t *testing.T) {
	t.Parallel()
	m := withPictures(t, 120)
	press(m, '?')
	if n := len(visible(m)); n != 0 {
		t.Errorf("%d pictures cover the window with the keys", n)
	}
	press(m, tea.KeyEscape)
	if len(visible(m)) == 0 {
		t.Error("the picture is gone after the window with the keys closed")
	}
	press(m, '1')
	if n := len(visible(m)); n != 0 {
		t.Errorf("%d pictures cover the files", n)
	}

	narrow := withPictures(t, 80)
	if n := len(visible(narrow)); n != 0 {
		t.Errorf("%d pictures cover the list of nodes", n)
	}
	press(narrow, tea.KeyTab)
	if len(visible(narrow)) == 0 {
		t.Error("the panel of the drawing has no picture")
	}
}

func TestTerminalIsAskedForKittyPicturesExceptInHerdr(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		environ  []string
		name     string
		protocol tea.ImageProtocol
	}{
		{[]string{"TERM_PROGRAM=rex", "LC_TERMINAL=other"}, "kitty", tea.ImageProtocolAuto},
		{[]string{"TERM_PROGRAM=ghostty"}, "", tea.ImageProtocolAuto},
		{[]string{"TERM_PROGRAM=herdr", "HERDR_ENV=1"}, "", tea.ImageProtocolHalfBlocks},
	} {
		name, protocol := tea.EnvMsg(imageEnvironment(c.environ)).Getenv("LC_TERMINAL"), imageProtocol(c.environ)
		if name != c.name || protocol != c.protocol {
			t.Errorf("%v gives the name %q and %v, want %q and %v", c.environ, name, protocol, c.name, c.protocol)
		}
	}
}
