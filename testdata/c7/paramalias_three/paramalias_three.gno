package paramalias_three

type A struct{ n int }

// Same(x, x, x) inhales three halves of x.n, which holds no state; Silicon
// does not use that today, but the premise names what the contract assumes.
// @ requires reads(p.n, 1/2) && reads(q.n, 1/2) && reads(r.n, 1/2)
// @ ensures reads(p.n, 1/2) && reads(q.n, 1/2) && reads(r.n, 1/2)
// @ ensures res0 == p.n
func Same(p, q, r *A) int {
	return p.n
}
