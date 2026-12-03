// PKGPATH: gno.land/r/gnoprove/verified/avlvault
package avlvault

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"
// @ use "std/realm"

// @ invariant balances != nil && totalHeld == sum(balances) && 0 <= totalHeld && totalHeld <= 9223372036854775807
var balances *avl.Tree = avl.NewTree()
var totalHeld int

// Deposit credits the calling address in balances and increases totalHeld.
// @ ensures totalHeld == old(totalHeld) + amount
// @ ensures bal(balances, string(callerOf(cur))) == old(bal(balances, string(callerOf(cur)))) + amount
// @ nopanic if amount > 0 && amount <= 9223372036854775807 - totalHeld
func Deposit(cur realm, amount int) {
	if amount <= 0 {
		panic("amount must be positive")
	}
	if amount > 9223372036854775807-totalHeld {
		panic("vault overflow")
	}
	caller := string(cur.Previous().Address())
	prev := 0
	if v := balances.Get(caller); v != nil {
		prev = int(v.(int64))
	}
	balances.Set(caller, int64(prev+amount))
	totalHeld += amount
}

// Withdraw debits only the calling address up to its deposited balance.
// @ ensures totalHeld == old(totalHeld) - amount
// @ ensures bal(balances, string(callerOf(cur))) == old(bal(balances, string(callerOf(cur)))) - amount
func Withdraw(cur realm, amount int) {
	if amount <= 0 {
		panic("amount must be positive")
	}
	caller := string(cur.Previous().Address())
	prev := 0
	if v := balances.Get(caller); v != nil {
		prev = int(v.(int64))
	}
	if amount > prev {
		panic("insufficient balance")
	}
	balances.Set(caller, int64(prev-amount))
	totalHeld -= amount
}

// BalanceOf returns the stored balance for addr without panicking.
// @ ensures result == bal(balances, string(addr))
// @ nopanic
func BalanceOf(addr address) int {
	v := balances.Get(string(addr))
	if v == nil {
		return 0
	}
	return int(v.(int64))
}
