package trtt138

// @ invariant T(t): t.n == 0
type T struct{ n int }

// @ requires t != nil
// @ ensures result == 0
func Look(t *T) int { return t.n }

type U struct{ n int }

// @ requires u != nil
func (u *U) Set(k int) { u.n = k }
