package emit2

import (
	"chain"
	"x/lib"
)

// lib.Fire stays opaque, so p.X is not known to keep any value across it.
// @ ensures res0 == 0
func AfterOpaque() int {
	p := &lib.T{}
	lib.Keep(p)
	chain.Emit("e")
	lib.Fire()
	return p.X
}

// The code writes p.X = 2 after Emit, so claiming it stayed 1 must fail.
// @ ensures res0 == 1
func WrittenAfter() int {
	p := &lib.T{}
	p.X = 1
	chain.Emit("e")
	p.X = 2
	return p.X
}
