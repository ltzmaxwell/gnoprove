package infermethodvalue

// A method value may run with any of its receiver's fields, wherever it
// is called: no footprint is inferred through it.

type T struct {
	n int
}

// @ ensures true
func (p *T) bump() { p.n++ }

// @ ensures p.n >= 0
func inferMethodValue(p *T) {
	f := p.bump
	f()
}
