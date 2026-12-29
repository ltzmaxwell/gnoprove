package heldinplace

type T struct{ n int }

type B struct{ p *T }

type A struct {
	in B
	k  int
}

// @ requires a != nil && reads(a.in)
func (a *A) In() *B { return &a.in }

// @ requires b != nil && reads(b.p)
func (b *B) Cell() **T { return &b.p }

// @ ensures result != nil && owns(result.in) && owns(result.in.p)
// @ ensures result.in.p != nil
func New() *A { return &A{} }
