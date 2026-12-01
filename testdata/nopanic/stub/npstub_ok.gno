// PKGPATH: gno.land/r/t307/ok
package ok

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// @ invariant deposits != nil && held == sum(deposits) && 0 <= held && held <= 9223372036854775807
var deposits *avl.Tree = avl.NewTree()
var held int

// @ ensures held == old(held) - old(bal(deposits, id))
// @ ensures result == old(bal(deposits, id))
// @ nopanic
func Release(id string) int {
	v := deposits.Get(id)
	if v == nil {
		return 0
	}
	amount := int(v.(int64))
	deposits.Set(id, int64(0))
	held -= amount
	return amount
}
