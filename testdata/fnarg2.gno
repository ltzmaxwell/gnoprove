package fnarg2

import "x/fnlib"

// The literal writes through the captured p; the VM returns 5 (shape 2).

// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func Do2(p *fnlib.T) int {
	p.N = 0
	fnlib.Run(func() { p.N = 5 })
	return p.N
}
