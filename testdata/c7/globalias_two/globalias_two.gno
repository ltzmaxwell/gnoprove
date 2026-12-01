package globalias_two

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = (*B)(ga)

/*@
predicate P(a *A, b *B) {
  owns(a.n) && owns(b.n)
}
@*/

// @ requires owns(P(ga, gb))
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(P(ga, gb))
	gb.n = 0
	ga.n = 5
	return gb.n
}
