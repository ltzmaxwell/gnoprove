// PKGPATH: gno.land/r/gnoprove/realms/chalfresh/runpersist
package runpersist

import (
	"gno.land/p/nt/avl/v0"

	c "gno.land/r/gnoprove/realms/c115freshc"
	v "gno.land/r/gnoprove/realms/c115freshv"
)

// C passes a tree it already persisted to V's entry; V stores it; C then
// mutates it with no entry of V running. V's invariant over it is false on
// the VM: exactly what the premise excludes (a caller realm that passes one
// of its own persisted objects is outside this certificate).
func main(cur realm) {
	c.Make(cross(cur))
	c.Give(cross(cur))
	c.Mint(cross(cur))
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
// total 0 sum 107 invariant false
