package reviewapi_test

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"testing"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/reviewapi"
)

func TestHighlightWireClasses(t *testing.T) {
	t.Parallel()
	spans := reviewapi.Spans{
		{Text: " "},
		{Class: highlight.ClassKeyword, Text: "var"},
		{Class: highlight.ClassString, Text: `"x"`},
		{Class: highlight.ClassComment, Text: "// x"},
		{Class: highlight.ClassNumber, Text: "1"},
		{Class: highlight.ClassFunction, Text: "f"},
		{Class: highlight.ClassType, Text: "int"},
		{Class: highlight.ClassOperator, Text: "+"},
	}
	wire, err := json.Marshal(spans)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"t": " "},
		{"c": "k", "t": "var"},
		{"c": "s", "t": `"x"`},
		{"c": "c", "t": "// x"},
		{"c": "m", "t": "1"},
		{"c": "f", "t": "f"},
		{"c": "t", "t": "int"},
		{"c": "o", "t": "+"},
	}
	if !slices.EqualFunc(got, want, maps.Equal) {
		t.Errorf("highlight spans = %s, want %v", wire, want)
	}
}
