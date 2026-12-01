package d02

import "x/lib"

// callee calls the function it is given and writes through the pointer it returns
// @ ensures res0 == 0
func D02() int {
	p := &lib.T{}
	lib.CallP(func() *lib.T { return p })
	return p.X
}
