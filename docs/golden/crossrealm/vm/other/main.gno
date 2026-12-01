// PKGPATH: gno.land/r/gnoprove/golden/other
package other

import a "gno.land/r/gnoprove/golden/crossrealm"

// One program for the other-caller twin: a third realm, not B, calls
// Deposit. The good code ends at 3; an A that trusts B's path ends at -1.
func main(cur realm) {
	println("before count", a.Count())
	a.Deposit(cross(cur), 3)
	println("after count", a.Count())
}

// Output:
// before count 0
// after count 3
