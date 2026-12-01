package globalias_dup_ok

type A struct{ n int }

var ga = &A{n: 3}

// Two halves of ga.n make one whole: satisfiable, not a duplicate.
// @ requires reads(ga.n) && reads(ga.n) && ga.n == 3
// @ ensures owns(ga.n)
// @ ensures res0 == 4
func Bump() int {
	ga.n = 4
	return ga.n
}
