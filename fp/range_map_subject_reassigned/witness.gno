package k96

type S struct{ M map[string]int }

// @ requires acc(p.M)
// @ ensures result == 100
func Bad(p *S) int {
	p.M = map[string]int{"a": 1}
	n := 0
	// @ invariant acc(p.M)
	for _, v := range p.M {
		p.M = map[string]int{"a": 100}
		n = v
	}
	return n
}
