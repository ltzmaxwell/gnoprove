package globalias_same

type A struct{ n int }
type B struct{ n int }

var ga = &A{}
var gb = (*B)(ga)

// VM: (*B)(ga) == gb is true (A172). Must not verify.
// @ requires owns(ga.n) && owns(gb.n)
// @ ensures owns(ga.n) && owns(gb.n)
// @ ensures res0 == false
func Same() bool { return (*B)(ga) == gb }
