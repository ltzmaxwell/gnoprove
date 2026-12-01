package globalias_param_any

type A struct{ n int }

var ga = &A{}

// VM: Bump(ga) returns 5. Must not verify.
// @ requires owns(x.(*A).n) && owns(ga.n)
// @ ensures res0 == 0
func Bump(x any) int {
	x.(*A).n = 0
	ga.n = 5
	return x.(*A).n
}
