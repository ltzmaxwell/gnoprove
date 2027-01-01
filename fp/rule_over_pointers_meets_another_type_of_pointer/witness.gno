package ruleoverpointersmeetsanothertypeofpointer

type S struct{ n int }
type Q struct{ n int }

/*@
pure func known(p *S) bool
{ true }
@*/

// @ requires forall p *S :: {known(p)} known(p) && x != 5 ==> any(p).(*S) == p
// @ ensures result == 5
func B(x int) int {
	q := &Q{}
	// @ assert known(q)
	if q == nil {
		return 5
	}
	return x
}
