package iv_unres

import "x/nope"

func write(x any) {}

// @ ensures res0 == 0
func F() int {
	var v nope.T
	var a any = v
	_ = len("a")
	write(a)
	return 0
}
