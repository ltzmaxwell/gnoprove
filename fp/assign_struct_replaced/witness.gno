package asg

type T struct{ X int }

// @ requires owns(p.X)
// @ ensures owns(p.X) && p.X == 3 && result == 7
func renew(p *T) int { *p = T{3}; return 7 }

// The VM evaluates t before the call, so the store lands in the struct renew replaced.
// @ ensures result == 7
func Store() int {
	t := T{1}
	t.X = renew(&t)
	return t.X
}
