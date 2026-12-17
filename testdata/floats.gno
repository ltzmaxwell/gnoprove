package flt

type P struct {
	name string
	w    float64
}

// A float carried through: stored, read back, compared with itself.
// @ requires acc(p.name) && acc(p.w)
// @ ensures  acc(p.name) && acc(p.w) && res0 == p.name
func label(p *P) string { return p.name }

// Red: NaN != NaN on the VM, so a float need not equal itself.
// @ requires acc(p.w)
// @ ensures  acc(p.w) && res0
func sameAsItself(p *P) bool { return p.w == p.w }

// @ requires acc(p.w)
// @ ensures  acc(p.w) && res0
func sameOrNaN(p *P) bool { return p.w == p.w || p.w != p.w }

// @ requires x == x
// @ ensures res0 == x
func pass(x float64) float64 { return x }

// Arithmetic is a function of its arguments and nothing more.
// @ requires (a + b) == (a + b)
// @ ensures res0 == a + b
func add(a float64, b float64) float64 { return a + b }

// A literal is a constant named after its text, so the same text is the
// same value -- and nothing more is claimed, not even that it differs
// from another literal.
// @ ensures res0 == 1.5
func fixed() float64 { return 1.5 }

// @ ensures res0
func sameLiteral() bool { return 1.5 == 1.5 }
