package quotename

// @ invariant T(t): t.s != "t"
type T struct{ s string }

// @ requires t != nil
// @ ensures result != "t"
func Look(t *T) string { return t.s }

type Sink interface{ Take(t *T) }

// @ requires s != nil
func Each(s Sink) {
	b := &T{}
	b.s = "t"
	s.Take(b)
}
