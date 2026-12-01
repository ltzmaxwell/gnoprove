package globalias_param

type A struct{ n int }

var ga = &A{}

func Get() *A { return ga }

// VM: Bump(Get()) returns 5, p is ga. Must not verify.
// @ requires owns(p.n) && owns(ga.n)
// @ ensures owns(p.n) && owns(ga.n)
// @ ensures res0 == 0
func Bump(p *A) int {
	p.n = 0
	ga.n = 5
	return p.n
}
