package p

type B struct{ S []int }

// @ requires acc(p.S) && len(p.S) == 3
// @ ensures result == 1
func P2(p *B) int {
	n := 0
	// @ invariant acc(p.S) && n == i_range && i_range <= 1
	// @ invariant i_range == 0 ==> len(p.S) == 3
	// @ invariant i_range == 1 ==> len(p.S) == 0
	for range p.S {
		n++
		p.S = []int{}
	}
	return n
}
