// @ noreentry busy
package latch5

import "x/lib"

var (
	g    = &lib.T{}
	busy bool
)

// @ requires !busy
// @ requires acc(g.X)
// @ ensures acc(g.X)
func Credit(a int) { g.X = g.X + a }

// @ requires !busy
// @ requires acc(g.X)
// @ ensures acc(g.X) && res0 == 0
func Payout() int {
	lib.Keep(g)
	v := g.X
	busy = true
	lib.Fire()
	busy = false
	return g.X - v
}
