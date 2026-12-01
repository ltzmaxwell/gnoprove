package attvar1

import "x/q2"

// SetMany is variadic over any: the caller hands it p twice; the callee
// writes xs[0].(*T).X = 7. The claim that p.X is still 0 is false.
// @ ensures res0 == 0
func variadicIface() int {
	p := &q2.T{}
	q2.SetMany(p, p)
	return p.X
}
