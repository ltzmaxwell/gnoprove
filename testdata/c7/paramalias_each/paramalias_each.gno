package paramalias_each

type P struct{ n int }

// @ requires reads(ps) && len(ps) == 1 && owns(m) && m != nil && has(m, 1)
// @ requires forall i int :: 0 <= i && i < len(ps) ==> reads(ps[i]) && owns(ps[i].n)
// @ requires forall k int :: has(m, k) ==> k == 1
// @ requires forall k int :: has(m, k) ==> owns(m[k].n)
// @ ensures result == 1
func F(ps []*P, m map[int]*P) int {
	ps[0].n = 1
	m[1].n = 2
	return ps[0].n
}
