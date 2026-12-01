// PKGPATH: gno.land/r/gnoprove/realms/chal104b/runmulti
package runmulti

import (
	a "gno.land/r/gnoprove/realms/c104bmultia"
	v "gno.land/r/gnoprove/realms/c104bmultiv"
)

func main(cur realm) {
	v.Add(cross(cur), "x", 5)
	a.Grab(cross(cur))
	a.Mint(cross(cur))
	println("total", v.Total(), "sum", sum(), "invariant", v.Total() == sum())
}

func sum() int64 {
	s := int64(0)
	v.Ledger().Iterate("", "", func(_ string, x any) bool {
		s += x.(int64)
		return false
	})
	return s
}

// Output:
// total 5 sum 105 invariant false
