package globalias_param_slice

type A struct{ n int }

var ga = &A{}

// VM: Bump([]*A{ga}) returns 5. Must not verify.
// @ requires ownsAll(s) && len(s) == 1 && owns(s[0].n) && owns(ga.n)
// @ ensures res0 == 0
func Bump(s []*A) int {
	s[0].n = 0
	ga.n = 5
	return s[0].n
}
