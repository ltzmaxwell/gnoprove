package heldclause

type T struct{ n int }

type B struct{ p *T }

type A struct{ *B }

// @ requires b != nil && reads(b.p)
func (b *B) Cell() **T { return &b.p }

// @ preserves a != nil && reads(a.B) && a.B != nil && reads(a.B.p)
// @ ensures result == (a.p != nil)
func F(a *A) bool { return true }
