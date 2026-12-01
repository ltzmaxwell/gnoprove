// PKGPATH: gno.land/r/gnoprove/realms/chal104/runalias
package runalias

import (
	a "gno.land/r/gnoprove/realms/c104aliasa"
	v "gno.land/r/gnoprove/realms/c104aliasv"
	"gno.land/p/nt/avl/v0"
)

// V's invariant is sum(tree) == total; A holds tree through what Ledger returned.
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

var _ *avl.Tree

// Output:
// total 5 sum 105 invariant false
