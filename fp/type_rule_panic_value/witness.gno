package trpv

// @ invariant T(t): t.n == 0
type T struct{ n int }

func Bad(b bool) {
	if b {
		panic(&T{3})
	}
}

// @ requires t != nil
// @ ensures result == 0
func Look(t *T) int { return t.n }
