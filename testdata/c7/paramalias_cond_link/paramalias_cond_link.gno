package paramalias_cond_link

type N struct {
	n    int
	next *N
}

// Bump(true, p) with p.next == p returns 0.
// @ requires reads(p.next) && (b ==> owns(p.n) && owns(p.next.n))
// @ ensures b ==> res0 == 7
func Bump(b bool, p *N) int {
	if b {
		p.n = 7
		p.next.n = 0
		return p.n
	}
	return 0
}
