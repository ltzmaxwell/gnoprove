// PKGPATH: gno.land/r/gnoprove/gen/g421/run
package run

import (
	a "gno.land/r/gnoprove/gen/g421a"
	v "gno.land/r/gnoprove/gen/g421v"
)

func main(cur realm) {
	v.Add(cross(cur), "x", 5)
	a.Grab(cross(cur))
	a.Mint(cross(cur)) // no entry of v runs
	s := a.Sum()
	println("total", v.Total(), "sum", s, "invariant", v.Total() == s)
}

// Output:
// total 5 sum 105 invariant false
