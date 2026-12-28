package cpwz

// @ invariant T(t): t.n == 0
type T struct{ n int }

type U struct{ n int }

// @ requires u != nil && owns(u.n)
// @ ensures  owns(u.n)
func (u *U) Set() { u.n = 3 }

func (t *T) U() *U { return (*U)(t) }

// @ requires t != nil
// @ ensures  result == 0
func (t *T) Look() int { return t.n }
