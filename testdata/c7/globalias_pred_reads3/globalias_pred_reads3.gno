package globalias_pred_reads3

type A struct{ n int }

var ga = &A{}

/*@
predicate P(a *A) {
  reads(a.n)
}
@*/

// VM: returns 0; P at 3 is 3/2 of ga.n. Must not verify.
// @ requires reads(P(ga), 3/1)
// @ ensures res0 == 7
func Bump() int {
	// @ unfold reads(P(ga), 3/1)
	return ga.n
}
