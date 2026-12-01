// PKGPATH: gno.land/r/gnoprove/realms/third/run
package run

import (
	r3 "gno.land/r/gnoprove/realms/thirdr3"
	v "gno.land/r/gnoprove/realms/thirdv"
)

// V proves Bump ensures count == old(count)+1 across its static call into
// C; R3's closure, left in C, re-enters V.Reset during that call.
func main(cur realm) {
	r3.Arm(cross(cur))
	before := v.Count()
	println("before: count", before)
	v.Bump(cross(cur))
	println("after: count", v.Count(), "ensures count == old(count)+1:", v.Count() == before+1)
}

// Output:
// before: count 0
// after: count 0 ensures count == old(count)+1: false
