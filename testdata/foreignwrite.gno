package foreignwrite

import "x/a"

// A contract-less foreign call may write through its pointer argument. Set
// writes p.X = 7, so the model must forget p.X across the call, not frame it
// as still zero. Both allocation forms below must therefore fail to prove the
// false "still zero" claim (T177/T183 soundness fix).

// @ ensures res0 == 0
func newForeign() int {
	p := new(a.T)
	a.Set(p)
	return p.X
}

// @ ensures res0 == 0
func literalForeign() int {
	p := &a.T{}
	a.Set(p)
	return p.X
}
