package globalias_dup

type A struct{ n int }

var ga = &A{}

// VM: Bump returns 5; owns(ga.n) twice is false, so it proved anything.
// @ requires owns(ga.n) && owns(ga.n)
// @ ensures res0 == 0
func Bump() int {
	ga.n = 5
	return ga.n
}
