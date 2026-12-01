package h01

import "x/lib"

func G() { lib.Run(func() {}) }

// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	lib.Set(p)
	return p.X
}
