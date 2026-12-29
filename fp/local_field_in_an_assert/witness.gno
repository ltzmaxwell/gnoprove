package heldlocal

type T struct{ n int }

type B struct{ p *T }

// @ requires b != nil && reads(b.p)
func (b *B) Cell() **T { return &b.p }

func F() bool {
	var b B
	b.Cell()
	// @ assert b.p != nil
	return b.p != nil
}
