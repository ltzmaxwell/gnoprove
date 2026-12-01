package paramalias_link

type A struct {
	n    int
	next *A
}

// Bump(p) with p.next == p returns 0.
// @ requires reads(p.next) && owns(p.n) && owns(p.next.n)
// @ ensures res0 == 7
func Bump(p *A) int {
	p.n = 7
	p.next.n = 0
	return p.n
}
