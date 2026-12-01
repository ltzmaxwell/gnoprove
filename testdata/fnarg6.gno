package fnarg6

import "x/fnlib"

// Kept now, run later by Fire; the VM returns 7 and 5 (shape 6).

var secret int

func Get() int { return secret }

// @ ensures res0 == 0
func Do6a() int {
	secret = 0
	fnlib.Keep(func() { secret = 7 })
	fnlib.Fire()
	return secret
}

// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func Do6b(p *fnlib.T) int {
	p.N = 0
	fnlib.Keep(func() { p.N = 5 })
	fnlib.Fire()
	return p.N
}
