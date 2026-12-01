// PKGPATH: gno.land/r/gnoprove/realms/chal104fx/runmethvalarg
package runmethvalarg

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/chal104fmethvalargv"
)

func main(cur realm) {
	v.Add(cross(cur), "x", 5)
	v.Touch(cross(cur))
	held := v.Ledger()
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
