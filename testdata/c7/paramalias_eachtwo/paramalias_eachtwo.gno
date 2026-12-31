package paramalias_eachtwo

type P struct{ n int }

// @ requires reads(ps) && len(ps) == 1 && reads(qs) && len(qs) == 1
// @ requires forall i int :: 0 <= i && i < len(ps) ==> reads(ps[i]) && owns(ps[i].n)
// @ requires forall i int :: 0 <= i && i < len(qs) ==> reads(qs[i]) && owns(qs[i].n)
// @ ensures result == 1
func F(ps, qs []*P) int {
	ps[0].n = 1
	qs[0].n = 2
	return ps[0].n
}
