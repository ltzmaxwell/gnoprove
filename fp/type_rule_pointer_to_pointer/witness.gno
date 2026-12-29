package trpp

// @ invariant T(t): t.n == 0
type T struct{ n int }

func Mk() **T { t := &T{3}; return &t }

// @ requires t != nil
// @ ensures result == 0
func Look(t *T) int { return t.n }
