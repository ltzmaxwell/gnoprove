// PKGPATH: gno.land/r/gnoprove/realms/chal110crun/runxappv
package runxappv

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c110cxappv"
)

// c110c-xappv: append onto a nil slice keeps the tree in g.S, but the exposed set misses it.
func main(cur realm) {
	v.Add(cross(cur), "x", 5)
	v.Keep(cross(cur))
	held := v.Ledger().S[0].T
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
