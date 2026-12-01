// grc20 Transfer's shape: two distinct balances, the sender's covering amount.
// The receiver's balance plus amount fits because two different keys' balances
// together fit in sum(t), which the invariant pins to total.
// @ invariant sum(t) == total
package ledgerpair

import (
	"math/overflow"

	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"
// @ use "std/overflow"

var (
	t     = avl.NewTree()
	total int64
)

// @ nopanic
// @ requires from != to
// @ requires t != nil
func Room(from, to string, amount int64) int64 {
	fromBal, toBal := int64(0), int64(0)
	if v := t.Get(from); v != nil {
		fromBal = v.(int64)
	}
	if v := t.Get(to); v != nil {
		toBal = v.(int64)
	}
	if amount < 0 || fromBal < amount || amount > total { // reading total bounds it to int64
		return 0
	}
	return overflow.Add64p(toBal, amount)
}
