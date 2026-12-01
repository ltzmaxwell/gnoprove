package attarr1

import "x/q"

// arrFieldPtr passes a pointer to a struct whose field is an array of
// pointers; the callee writes h.A[0].X, the caller reads p.X.
// @ ensures res0 == 0
func arrFieldPtr() int {
	p := &q.T{}
	h := &q.ArrH{A: [2]*q.T{p, nil}}
	q.SetArrFieldPtr(h)
	return p.X
}
