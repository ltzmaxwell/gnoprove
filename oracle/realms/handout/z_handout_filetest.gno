// PKGPATH: gno.land/r/gnoprove/realms/handout/run
package run

import (
	a "gno.land/r/gnoprove/realms/handouta"
	v "gno.land/r/gnoprove/realms/handoutv"
)

// V's invariant is sum(tree) == total. A stores the tree V handed out in one
// call and writes it in a later one (borrow rule #2), no entry of V running.
func main(cur realm) {
	v.Add(cross(cur), "x", 5)
	println("before: total", v.Total(), "sum", sum())
	a.Grab(cross(cur))
	a.Mint(cross(cur))
	println("after: total", v.Total(), "sum", sum(), "invariant", v.Total() == sum())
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
// before: total 5 sum 5
// after: total 5 sum 105 invariant false
