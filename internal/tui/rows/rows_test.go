package rows_test

import (
	"testing"

	"github.com/jacoelho/rvw/internal/tui/rows"
)

func TestScroll(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ top, cursor, height, count, want int }{
		"cursor inside":        {3, 5, 10, 100, 3},
		"cursor above":         {3, 1, 10, 100, 1},
		"cursor below":         {3, 13, 10, 100, 4},
		"list became shorter":  {90, 4, 10, 12, 2},
		"list fits":            {5, 5, 10, 8, 0},
		"window without lines": {5, 5, 0, 8, 0},
		"empty list":           {5, 0, 10, 0, 0},
	} {
		if got := rows.Scroll(c.top, c.cursor, c.height, c.count); got != c.want {
			t.Errorf("%s: Scroll = %d; want %d", name, got, c.want)
		}
	}
}
