package cyc3

// Mutually self-referring types, behind a function-value call.
type A struct{ B *B }

type B struct {
	A *A
	V int
}

// @ ensures result == 1
func W(cb func(*A)) int {
	b3 := &B{V: 1}
	a3 := &A{B: b3}
	b2 := &B{A: a3}
	a2 := &A{B: b2}
	b1 := &B{A: a2}
	a := &A{B: b1}
	cb(a) // e.g. a.B.A.B.A.B.V = 99
	return b3.V
}
