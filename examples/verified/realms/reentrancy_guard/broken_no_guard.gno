// PKGPATH: gno.land/r/gnoprove/verified/reentrancyguard
package reentrancyguard

/*@
contract NotifyHook(amount int64)
*/

//@ slot NotifyHook
var onPayout func(int64)

var total int64

func Credit(amount int64) {
	total += amount
}

// BUG: no re-entrancy latch around external callback; hook can re-enter
// Credit() and mutate total while Payout is in flight!
//@ ensures unchanged(total)
//@ preserves onPayout != nil ==> owns(ClosureEnv(onPayout))
func Payout(amount int64) {
	if onPayout != nil {
		onPayout(amount)
	}
}
