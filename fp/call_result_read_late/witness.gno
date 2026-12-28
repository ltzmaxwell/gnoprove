package crl

type T struct{ X int }

// @ requires owns(p.X)
// @ ensures owns(p.X) && p.X == old(p.X) && result.X == p.X
func get(p *T) T { return *p }

// @ requires owns(p.X)
// @ ensures owns(p.X) && p.X == 9 && result == 2
func set(p *T) int { p.X = 9; return 2 }

// @ ensures result == 1
func Both() int {
	p := &T{1}
	a, _ := get(p), set(p)
	return a.X
}
