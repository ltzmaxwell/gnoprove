// @ noreentry busy
package latch4

import "x/lib"

var (
	total int
	busy  bool
)

// @ requires !busy
func Credit(a int) { total = total + a }

// @ requires !busy
// @ ensures res0 == 0
func Payout() int {
	lib.KeepI(&total)
	v := total
	busy = true
	lib.Fire()
	busy = false
	return total - v
}
