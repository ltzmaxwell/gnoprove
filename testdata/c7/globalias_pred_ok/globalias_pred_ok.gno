package globalias_pred_ok

type A struct{ n int }

var ga = &A{}
var gc = &A{}

/*@
predicate P(a *A) {
  owns(a.n)
}
@*/

// Distinct allocations: gc.n = 0 survives ga.n = 5.
// @ requires owns(P(ga)) && owns(P(gc))
// @ ensures owns(ga.n) && owns(gc.n)
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(P(ga))
	// @ unfold owns(P(gc))
	gc.n = 0
	ga.n = 5
	return gc.n
}
