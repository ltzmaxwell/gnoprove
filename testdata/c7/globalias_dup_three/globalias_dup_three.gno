package globalias_dup_three

type A struct{ n int }

var ga = &A{}

// VM: returns 0; three halves are more than whole. Must not verify.
// @ requires reads(ga.n) && reads(ga.n) && reads(ga.n)
// @ ensures res0 == 7
func Bump() int {
	return ga.n
}
