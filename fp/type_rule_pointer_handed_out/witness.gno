package trph

// @ invariant t(x): x.p != nil && owns(*x.p) && *x.p == 0
type t struct{ p *int }

func New() *t        { return &t{new(int)} }
func (x *t) P() *int { return x.p }

// @ requires x != nil
// @ ensures result == 0
func (x *t) Get() int { return *x.p }
