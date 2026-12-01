package o3

import "x/lib"

// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	lib.Run(func() { lib.Set(p) })
	return p.X
}
