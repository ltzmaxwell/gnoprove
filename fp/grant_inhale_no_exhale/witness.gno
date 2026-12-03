package k74

type T struct{ X int }

// @ requires acc(p) && acc(p.X)
// @ grant acc(p.X)
// @ ensures result == 2
func F(p *T) (result int) { return p.X + 1 }
