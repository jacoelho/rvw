//go:build race

package highlight_test

import "time"

// budget is ten times the server's highlighting budget, because the race detector slows a scanner about that
// much. It still stops a scanner that rescans its input.
const budget = 20 * time.Second
