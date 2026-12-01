package globalias_embed

type A struct{ n int }
type E struct{ *A }

var ga = &A{}
var ge = &E{ga}

// @ requires owns(ge.A) && owns(ge.A.n) && owns(ga.n)
// @ ensures res0 == 0
func Bump() int {
	ge.A.n = 0
	ga.n = 5
	return ge.A.n
}
