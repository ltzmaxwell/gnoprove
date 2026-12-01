package inferstored

// A pointer stored into package state may be the very object a global
// names, so a permission inferred for it would assume they differ.

type T struct {
	n int
}

var keep *T

// @ ensures p.n == 1
func inferStored(p *T) {
	p.n = 1
	keep = p
}
