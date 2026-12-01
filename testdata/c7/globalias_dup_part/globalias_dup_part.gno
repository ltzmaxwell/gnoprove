package globalias_dup_part

type A struct{ n int }

var ga = &A{}

// VM: returns 5; owns plus reads is more than whole. Must not verify.
// @ requires owns(ga.n) && reads(ga.n)
// @ ensures res0 == 0
func Bump() int {
	ga.n = 5
	return ga.n
}
