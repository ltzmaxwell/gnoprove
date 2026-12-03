package f09

type T struct{ X int }
type I interface{ M(p *T) }

// @ ensures res0 == 0
func F(i I) int {
	p := &T{}
	i.M(p)
	return p.X
}
