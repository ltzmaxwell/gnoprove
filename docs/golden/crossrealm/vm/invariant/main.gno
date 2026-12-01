// PKGPATH: gno.land/r/gnoprove/golden/invariant
package invariant

import (
	a "gno.land/r/gnoprove/golden/crossrealm"
	b "gno.land/r/gnoprove/golden/crossrealmb"
)

// One program for the invariant twin: it prints A's count around B's
// call. Good code ends at 5; a Deposit that subtracts 10 ends at -5.
func main(cur realm) {
	println("before count", a.Count(), "box", a.Box().Note)
	n := b.Pay(cross(cur))
	println("after count", n, "box", a.Box().Note)
}

// Output:
// before count 0 box 1
// after count 5 box 1
