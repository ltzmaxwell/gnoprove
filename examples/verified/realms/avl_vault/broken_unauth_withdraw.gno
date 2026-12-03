// PKGPATH: gno.land/r/gnoprove/verified/avlvault
package avlvault

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"
// @ use "std/realm"

// @ invariant balances != nil && totalHeld == sum(balances) && 0 <= totalHeld && totalHeld <= 9223372036854775807
var balances *avl.Tree = avl.NewTree()
var totalHeld int

// @ ensures totalHeld == old(totalHeld) - amount
// @ ensures bal(balances, string(callerOf(cur))) == old(bal(balances, string(callerOf(cur)))) - amount
func Withdraw(cur realm, from address, amount int) {
	if amount <= 0 {
		panic("amount must be positive")
	}
	// BUG: debits attacker-supplied `from` instead of `cur.Previous().Address()`!
	key := string(from)
	prev := 0
	if v := balances.Get(key); v != nil {
		prev = int(v.(int64))
	}
	if amount > prev {
		panic("insufficient balance")
	}
	balances.Set(key, int64(prev-amount))
	totalHeld -= amount
}
