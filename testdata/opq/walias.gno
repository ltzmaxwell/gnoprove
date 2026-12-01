package walias

import "x/alib"

// After Swap, a.F is q. Writing a.F.G writes q.G: the VM returns 5.
// @ requires acc(a.F) && acc(a.F.G) && acc(q.G)
// @ ensures  acc(q.G) && res0 == 0
func F(a *alib.A, q *alib.N) int {
	alib.Swap(a, q)
	q.G = 0
	a.F.G = 5
	return q.G
}
