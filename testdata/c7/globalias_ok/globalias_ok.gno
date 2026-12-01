package globalias_ok

type A struct{ n int }

var ga = &A{}
var gc = &A{}

// Distinct allocations: gc.n = 0 survives ga.n = 5.
// @ requires owns(ga.n) && owns(gc.n)
// @ ensures owns(ga.n) && owns(gc.n)
// @ ensures res0 == 0
func Bump() int {
	gc.n = 0
	ga.n = 5
	return gc.n
}
