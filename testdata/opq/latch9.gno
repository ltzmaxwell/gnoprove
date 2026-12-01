// @ noreentry busy
package latch9

import "x/lib"

var (
	total int
	busy  bool
)

// @ requires !busy
func Credit() { total = 7 }

// @ requires !busy
// @ ensures res0 == 0
func Payout() int {
	v := total
	busy = true
	lib.Run(Credit)
	busy = false
	return total - v
}
