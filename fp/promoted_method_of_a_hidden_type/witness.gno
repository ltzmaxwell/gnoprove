package pmoh178

// @ invariant T: t.base == base{}
type T struct{ base }

type base struct{ n int }

// @ requires owns(x.n)
func (x *base) SetV(n int) { x.n = n }

// @ ensures result == 0
func (t *T) Get() int { return t.base.n }

func New() *T { return &T{} }
