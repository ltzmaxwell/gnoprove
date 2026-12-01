package globalias_over_one

type A struct{ n int }

var ga = &A{}

// VM: returns 0; a share of 2 holds no state. Must not verify.
// @ requires reads(ga.n, 2/1)
// @ ensures res0 == 7
func Bump() int {
	return ga.n
}
