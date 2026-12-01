package sibl

type T struct {
	X int
}

// B writes through its pointer; a caller with no body for B must not keep X.
func B(p *T) {
	p.X = 7
}
