package source_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/jacoelho/rvw/internal/source"
)

func TestLargeLimitsStatesTheLargeFileConstants(t *testing.T) {
	lines := strconv.Itoa(source.LargeLines)
	for i := len(lines) - 3; i > 0; i -= 3 {
		lines = lines[:i] + "," + lines[i:]
	}
	if want := fmt.Sprintf("%d MiB or %s lines", source.LargeBytes>>20, lines); source.LargeLimits != want {
		t.Fatalf("LargeLimits = %q, want %q", source.LargeLimits, want)
	}
}
