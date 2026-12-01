package fnarg1

import "x/fnlib"

// The literal writes secret, which no exported function writes; the VM
// returns 7, so this claim is false (T225 witness, shape 1).

var secret int

func Get() int { return secret }

// @ ensures res0 == 0
func Do1() int {
	secret = 0
	fnlib.Run(func() { secret = 7 })
	return secret
}
