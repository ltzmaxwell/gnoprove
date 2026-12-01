package fnarg4

import "x/fnlib"

// A function value of unknown origin writes p.N; the VM returns 5 (shape 4).

// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func Do4(p *fnlib.T) int {
	f := fnlib.Make(p)
	p.N = 0
	fnlib.Run(f)
	return p.N
}
