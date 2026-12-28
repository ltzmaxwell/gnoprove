package triki139

// @ invariant T(t): t.n == 0
type T struct{ n int }

// @ requires t != nil
// @ ensures result == 0
func Look(t *T) int { return t.n }

type Sink interface{ Take(t *T) }

// @ requires s != nil
func Each(s Sink) {
	b := &T{}
	s.Take(b)
	b.n = 5
}
