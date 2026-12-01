package s02

type T struct{ X int }

// @ ensures res0 == 0
func F() int {
	p := &T{}
	keep(p)
	p.X = 0
	fire()
	return p.X
}
