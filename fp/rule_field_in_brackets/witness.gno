package rfib179

// @ invariant T(t): (t).n == 0
type T struct{ n int }

// @ requires t != nil
// @ ensures result == 0
func (t *T) Get() int { return t.n }

// @ requires t != nil
func (t *T) P() *int { return &t.n }
