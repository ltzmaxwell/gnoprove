package globalias_pred_owns2

type A struct{ n int }

var ga = &A{}

/*@
predicate P(a *A) {
  owns(a.n)
}
@*/

// VM: returns 0; P at 2 owns ga.n twice over. Must not verify.
// @ requires reads(P(ga), 2/1)
// @ ensures res0 == 7
func Bump() int {
	// @ unfold reads(P(ga), 1/1)
	// @ unfold reads(P(ga), 1/1)
	return 0
}
