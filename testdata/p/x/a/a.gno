package a

// T is a foreign struct with an exported field the caller can read back.
type T struct {
	X int
}

// Set writes X through its pointer. A caller has no contract for Set, so
// once it is called the caller must not keep knowing X (T177/T183 fix).
func Set(p *T) {
	p.X = 7
}
