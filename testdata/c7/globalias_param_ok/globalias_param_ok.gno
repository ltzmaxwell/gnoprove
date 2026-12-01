package globalias_param_ok

type A struct {
	n int
	m int
}

var ga = &A{}

func Get() *A { return ga }

// p.m and ga.n are different fields even when p is ga.
// @ requires owns(p.m) && owns(ga.n)
// @ ensures owns(p.m) && owns(ga.n)
// @ ensures res0 == 0
func Bump(p *A) int {
	p.m = 0
	ga.n = 5
	return p.m
}
