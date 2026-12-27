package mkl

type T struct{ X int }

// @ requires owns(p.X)
// @ ensures owns(p.X) && p.X == 9 && result == 2
func set(p *T) int { p.X = 9; return 2 }

// @ ensures result == 2
func Put() int {
	p := &T{1}
	m := map[T]int{}
	m[*p] = set(p)
	return m[T{1}]
}
