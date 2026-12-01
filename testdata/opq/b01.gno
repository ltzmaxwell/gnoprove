package b01

import "x/lib"

// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	b := lib.NewBox()
	b.Put(p)
	p.X = 0
	b.Poke()
	return p.X
}
