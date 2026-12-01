// PKGPATH: gno.land/r/gnoprove/realms/curcall/run
package run

import (
	a "gno.land/r/gnoprove/realms/curcalla"
	v "gno.land/r/gnoprove/realms/curcallv"
)

// V proves limit >= 0, trusting a caller with Previous() == V to be its own
// code; A's closure, cur-called by V.Fire with V's cur, spoofs that caller.
func main(cur realm) {
	v.Raise(cross(cur))
	println("before: limit", v.Limit())
	a.Arm(cross(cur))
	v.Fire(cross(cur))
	println("after: limit", v.Limit(), "invariant limit >= 0:", v.Limit() >= 0)
}

// Output:
// before: limit 1
// after: limit -1 invariant limit >= 0: false
