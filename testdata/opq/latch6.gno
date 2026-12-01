// @ noreentry busy
package latch6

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
	v := total
	busy = true
	lib.Run(func() { total = 7 })
	busy = false
	return total - v
}
