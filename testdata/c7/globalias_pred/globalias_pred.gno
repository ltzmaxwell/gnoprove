package globalias_pred

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = (*B)(ga)

/*@
predicate P(a *A) {
  owns(a.n)
}
@*/

// @ requires owns(P(ga)) && owns(gb.n)
// @ ensures owns(ga.n) && owns(gb.n)
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(P(ga))
	gb.n = 0
	ga.n = 5
	return gb.n
}
