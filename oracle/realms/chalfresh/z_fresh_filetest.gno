// PKGPATH: gno.land/r/gnoprove/realms/chalfresh/runfresh
package runfresh

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c115freshv"
)

// A user realm passes a fresh tree to V's entry, which stores it; V's later
// entry writes it. The object was unreal at entry and became V's on storage,
// so the write does not panic: the T115 fresh-argument premise.
func main(cur realm) {
	fresh := avl.NewTree()
	v.Set(cross(cur), fresh)
	v.Add(cross(cur), "x", 5)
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
// total 5 sum 5 invariant true
