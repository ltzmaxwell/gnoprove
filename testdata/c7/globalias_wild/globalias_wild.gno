package globalias_wild

type A struct{ n int }

var ga = &A{}

// VM: returns 0; a whole share plus a wildcard holds no state. Must not verify.
// @ requires owns(ga.n) && reads(ga.n, wildcard)
// @ ensures res0 == 7
func Bump() int {
	return ga.n
}
