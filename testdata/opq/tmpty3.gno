package tmpty3

import "x/lib"

// A pointer operand is copied before a later call in the same expression.
// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	h := &lib.H{P: p}
	v := p.X
	lib.Take2(h.P, lib.Ret7(h.P))
	return p.X - v
}
