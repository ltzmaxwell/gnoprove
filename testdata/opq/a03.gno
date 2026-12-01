package a03

import "x/lib"

// @ ensures res0 == 0
func F() int {
	x := 0
	lib.KeepI(&x)
	x = 0
	lib.Fire()
	return x
}
