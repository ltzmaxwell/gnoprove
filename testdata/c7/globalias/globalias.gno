package globalias

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = (*B)(ga)

// VM: gb aliases ga, so Bump returns 5 (A172). Must not verify.
// @ requires owns(ga.n) && owns(gb.n)
// @ ensures owns(ga.n) && owns(gb.n)
// @ ensures res0 == 0
func Bump() int {
	gb.n = 0
	ga.n = 5
	return gb.n
}
