// Package rows scrolls a list of rows in a window of screen lines.
package rows

// Scroll returns the first shown row of a window of height rows over count rows, starting from top and
// moving only as far as needed to show cursor.
func Scroll(top, cursor, height, count int) int {
	if height <= 0 {
		return 0
	}
	top = min(top, cursor)
	top = max(top, cursor-height+1)
	return max(0, min(top, count-height))
}

// Clamp returns the row nearest to i among count rows, and 0 when there are none.
func Clamp(i, count int) int { return max(0, min(i, count-1)) }
