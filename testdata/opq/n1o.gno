package n1o

import "x/lib"

// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	f := func() { lib.Set(p) }
	f()
	return p.X
}
