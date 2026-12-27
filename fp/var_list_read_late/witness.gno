package vrl

type T struct{ X int }

// @ requires owns(p.X)
// @ ensures owns(p.X) && p.X == 9 && result == 2
func set(p *T) int { p.X = 9; return 2 }

// The same list with := is refused.
// @ ensures result == 1
func Both() int {
	p := &T{1}
	var a, _ = *p, set(p)
	return a.X
}
