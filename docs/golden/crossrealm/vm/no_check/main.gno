// PKGPATH: gno.land/r/gnoprove/golden/nocheck
package nocheck

import (
	a "gno.land/r/gnoprove/golden/crossrealm"
)

// One program for the missing-sign-check twin: Deposit(-5) with no recover.
// The good code panics here; the twin accepts it and the count goes negative.
func main(cur realm) {
	println("before count", a.Count())
	a.Deposit(cross(cur), -5)
	println("after count", a.Count())
}

// Output:
// before count 0
// after count -5
