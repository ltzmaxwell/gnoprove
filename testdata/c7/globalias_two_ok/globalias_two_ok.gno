package globalias_two_ok

type A struct{ n int }

var ga = &A{}
var gc = &A{}

/*@
predicate P(a *A, b *A) {
  owns(a.n) && owns(b.n)
}
@*/

// @ requires owns(P(ga, gc))
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(P(ga, gc))
	gc.n = 0
	ga.n = 5
	return gc.n
}
