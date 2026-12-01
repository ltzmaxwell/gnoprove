package globalias_link

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = &B{}

// After Link, gb aliases ga.
func Link() { gb = (*B)(ga) }

// VM: Link then Bump returns 5. Must not verify.
// @ requires owns(ga.n) && owns(gb.n)
// @ ensures owns(ga.n) && owns(gb.n)
// @ ensures res0 == 0
func Bump() int {
	gb.n = 0
	ga.n = 5
	return gb.n
}
