// PKGPATH: gno.land/r/gnoprove/realms/chal104cx/runfieldref
package runfieldref

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104cfieldrefv"
)

func main(cur realm) {
	v.Add(cross(cur), "x", 5)
	v.Put(cross(cur))
	held := v.Ledger().T
	held.Set("a", int64(100)) // no entry of v runs
	println("total", v.Total(), "sum", sum(held), "invariant", v.Total() == sum(held))
}

func sum(t *avl.Tree) int64 {
	s := int64(0)
	t.Iterate("", "", func(_ string, x any) bool {
		s += x.(int64)
		return false
	})
	return s
}

// Output:
// total 5 sum 105 invariant false
