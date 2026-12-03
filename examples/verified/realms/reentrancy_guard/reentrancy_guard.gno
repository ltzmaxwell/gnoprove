// PKGPATH: gno.land/r/gnoprove/verified/reentrancyguard
//@ noreentry busy
package reentrancyguard

/*@
contract NotifyHook(amount int64)
*/

//@ slot NotifyHook
var onPayout func(int64)

var (
	busy  bool
	total int64
)

// Credit adds amount to total; guarded by the re-entrancy latch.
//@ requires !busy && total >= 0 && amount > 0 && amount <= MaxInt64 - total
//@ ensures  !busy && total == old(total) + amount
func Credit(amount int64) {
	if busy {
		panic("reentrant call")
	}
	total += amount
}

// Payout invokes the registered callback hook under the re-entrancy latch,
// proving total is preserved across any potential re-entry.
//@ requires !busy
//@ ensures  !busy && unchanged(total)
//@ preserves onPayout != nil ==> owns(ClosureEnv(onPayout))
func Payout(amount int64) {
	if busy {
		panic("reentrant call")
	}
	busy = true
	if onPayout != nil {
		onPayout(amount)
	}
	busy = false
}
