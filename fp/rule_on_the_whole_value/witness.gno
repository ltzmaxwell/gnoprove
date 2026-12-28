package rotw180

// @ invariant T(t): t.m == 0 && *t == T{}
type T struct{ m, n int }

func (t *T) P() *int { return &t.n }

// @ ensures result == 0
func (t *T) Get() int { return t.n }
