package pred3

import "x/lib"

/*@
predicate P(q *lib.T) { acc(q.X) }
predicate Q(h *lib.H) { acc(h.P) && acc(P(h.P)) }
@*/

// @ requires acc(h.P) && acc(h.P.X)
// @ ensures res == 0
func F(h *lib.H) (res int) {
	p := h.P
	v := p.X
	// @ fold acc(P(p))
	// @ fold acc(Q(h))
	lib.Keep(p)
	lib.Fire()
	// @ unfold acc(Q(h))
	// @ unfold acc(P(h.P))
	return h.P.X - v
}
