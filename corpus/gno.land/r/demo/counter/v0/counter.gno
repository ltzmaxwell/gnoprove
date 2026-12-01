// Verbatim from gno.land/r/demo/counter: the whole package, but for `// @`
// lines. Proved: the counter is never negative, Increment adds exactly one
// and returns the new count, and Render is that count in decimal.
package counter

// @ use "std/strconv"

import "strconv"

// The counter only ever grows from its zero value, so it is never negative.
// @ invariant counter >= 0

var counter int

// Increment adds one to the counter and returns the new value.
// @ requires counter < MaxInt64
// @ ensures counter == old(counter) + 1 && result == counter
func Increment(_ realm) int {
	counter++
	return counter
}

// Render returns the counter in decimal.
// @ ensures result == strconv.Itoa(counter)
func Render(_ string) string {
	return strconv.Itoa(counter)
}
