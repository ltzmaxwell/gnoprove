// PKGPATH: gno.land/r/gnoprove/realms/chalfresh/runfresh
package runfresh

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c115freshv"
)

// A user realm passes a fresh tree to V's entry, which stores it; the caller
// then writes the tree it still holds. V's invariant over it is false.
func main(cur realm) {
	fresh := avl.NewTree()
	v.Set(cross(cur), fresh)
	fresh.Set("x", int64(5))
	held := v.Ledger()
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
// total 0 sum 5 invariant false
