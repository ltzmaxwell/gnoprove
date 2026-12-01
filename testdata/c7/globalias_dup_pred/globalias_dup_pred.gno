package globalias_dup_pred

type A struct{ n int }

var ga = &A{}

/*@
predicate P(a *A, b *A) {
  owns(a.n) && owns(b.n)
}
@*/

// VM: Bump returns 5; P(ga, ga) grants ga.n twice. Must not verify.
// @ requires owns(P(ga, ga))
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(P(ga, ga))
	ga.n = 5
	return ga.n
}
