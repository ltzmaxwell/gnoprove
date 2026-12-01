package globalias_abs

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = (*B)(ga)

/*@
predicate P(a *A)
@*/

// @ requires owns(P(ga)) && owns(gb.n)
// @ ensures owns(P(ga)) && owns(gb.n) && res0 == 7
func Bump() int {
	gb.n = 7
	return gb.n
}
