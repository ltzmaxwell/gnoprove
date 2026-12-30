package paramalias_eachglob

type P struct{ n int }

// @ invariant g.n >= 0
var g = &P{}

// @ requires len(ps) == 1
// @ requires forall i int :: 0 <= i && i < len(ps) ==> reads(ps[i]) && owns(ps[i].n)
// @ ensures g.n >= 0
func F(ps []*P) int {
	ps[0].n = -5
	return g.n
}

func G() *P { return g }
