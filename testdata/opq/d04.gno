package d04

import "x/lib"

// @ ensures res0 == 0
func F() int {
	t := &lib.T2{}
	lib.Call(t)
	return t.X
}

// @ ensures res0 == 0
func G() int {
	t := &lib.T2{}
	var i lib.I = t
	lib.Call(i)
	return t.X
}
