//go:build !race

package highlight_test

import "time"

// budget is the server's highlighting budget per side (REQ-HL-002).
const budget = 2 * time.Second
