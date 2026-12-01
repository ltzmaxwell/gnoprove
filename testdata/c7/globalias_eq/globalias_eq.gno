package globalias_eq

type A struct{ n int }

var ga = &A{}
var gb = ga

// VM: gb is ga, so Bump returns 5. Must not verify.
// @ requires owns(ga.n) && owns(gb.n)
// @ ensures owns(ga.n) && owns(gb.n)
// @ ensures res0 == 0
func Bump() int {
	gb.n = 0
	ga.n = 5
	return gb.n
}
