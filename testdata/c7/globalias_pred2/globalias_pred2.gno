package globalias_pred2

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = (*B)(ga)

/*@
predicate P(a *A) {
  owns(a.n)
}
predicate Q(b *B) {
  owns(b.n)
}
@*/

// @ requires owns(P(ga)) && owns(Q(gb))
// @ ensures owns(ga.n) && owns(gb.n)
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(P(ga))
	// @ unfold owns(Q(gb))
	gb.n = 0
	ga.n = 5
	return gb.n
}
