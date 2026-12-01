// @ noreentry busy
package l6

import "x/lib"

var (
	total int
	busy  bool
)

type Ctr struct{ n int }

// @ requires !busy
func (c *Ctr) Set() { total = 7 }

// @ requires !busy
func Credit(a int) { total = total + a }

// @ requires !busy
// @ ensures res0 == 0
func Payout() int {
	v := total
	lib.Call(&Ctr{})
	busy = true
	busy = false
	return total - v
}
