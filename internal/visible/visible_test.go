package visible_test

import (
	"encoding/json/v2"
	"os"
	"testing"

	"github.com/jacoelho/rvw/internal/visible"
)

type marked struct {
	Text string `json:"text"`
	Want string `json:"want"`
}

type cases struct {
	Marked    []marked `json:"marked"`
	Unchanged []string `json:"unchanged"`
	Slices    []struct {
		Before string `json:"before"`
		Text   string `json:"text"`
		After  string `json:"after"`
		Want   string `json:"want"`
	} `json:"slices"`
	Lines []marked `json:"lines"`
}

func readCases(t *testing.T) cases {
	t.Helper()
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(data, &c, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHiddenCharactersAreMarked(t *testing.T) {
	t.Parallel()
	c := readCases(t)
	for _, x := range c.Marked {
		if got := visible.Text(x.Text); got != x.Want {
			t.Errorf("Text(%+q) = %+q; want %+q", x.Text, got, x.Want)
		}
	}
	for _, x := range c.Unchanged {
		if got := visible.Text(x); got != x {
			t.Errorf("Text(%+q) = %+q; want it unchanged", x, got)
		}
	}
	for _, x := range c.Lines {
		if got := visible.Slice(x.Text+"\n", 0, len(x.Text)); got != x.Want {
			t.Errorf("Slice of %+q before a line feed = %+q; want %+q", x.Text, got, x.Want)
		}
	}
}

func TestSliceIsMarkedWithinTheWholeText(t *testing.T) {
	t.Parallel()
	for _, x := range readCases(t).Slices {
		from := len(x.Before)
		if got := visible.Slice(x.Before+x.Text+x.After, from, from+len(x.Text)); got != x.Want {
			t.Errorf("Slice of %+q in %+q, %+q = %+q; want %+q", x.Text, x.Before, x.After, got, x.Want)
		}
	}
}

func TestInvalidUTF8IsReplaced(t *testing.T) {
	t.Parallel()
	if got, want := visible.Text("a\x9bb"), "a\ufffdb"; got != want {
		t.Errorf("Text of a raw C1 byte = %+q; want %+q", got, want)
	}
}
