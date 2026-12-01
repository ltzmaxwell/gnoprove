package v1

import "x/lib"

// @ ensures res0 == 1
func F() int {
	r := 1
	lib.Nop()
	return r
}
