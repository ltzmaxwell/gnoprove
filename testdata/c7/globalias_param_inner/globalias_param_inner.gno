package globalias_param_inner

type A struct{ n int }

var ga = &A{}

// bump is no entry: each caller here proves p and ga are separate.
// @ requires owns(p.n) && owns(ga.n)
// @ ensures owns(p.n) && owns(ga.n)
// @ ensures res0 == 0
func bump(p *A) int {
	p.n = 0
	ga.n = 5
	return p.n
}

// @ requires owns(ga.n)
// @ ensures owns(ga.n)
// @ ensures res0 == 0
func Bump() int { return bump(&A{}) }
