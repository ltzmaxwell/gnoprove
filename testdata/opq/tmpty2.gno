package tmpty2

import "x/lib"

// A struct value temporary carries the pointer into the opaque call.
// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	v := p.X
	lib.SetH(lib.H{P: p})
	return p.X - v
}
