// @ noreentry busy
package l10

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
	lib.Fire()
	busy = false
	return total - v
}
