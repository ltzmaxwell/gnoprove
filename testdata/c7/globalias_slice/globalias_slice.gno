package globalias_slice

type A struct{ n int }

var ga = &A{}
var gs = []*A{ga}

// @ requires owns(gs) && len(gs) == 1 && owns(gs[0]) && owns(gs[0].n) && owns(ga.n)
// @ ensures res0 == 0
func Bump() int {
	gs[0].n = 0
	ga.n = 5
	return gs[0].n
}
