// PKGPATH: gno.land/r/gnoprove/golden/abort
package abort

import (
	a "gno.land/r/gnoprove/golden/crossrealm"
)

// The good code's own overflow evidence: fill the counter to MaxInt with one
// normal deposit, then a +1 aborts the transaction before it writes.
func main(cur realm) {
	a.Deposit(cross(cur), 9223372036854775807)
	println("count at max", a.Count())
	a.Deposit(cross(cur), 1)
	println("unreachable count", a.Count())
}

// Error:
// deposit overflows
