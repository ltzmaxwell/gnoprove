package cycsib_ab

// Mutually self-referring types, behind a sibling-file call.
// @ ensures result == 1
func W() int {
	b3 := &B{V: 1}
	a3 := &A{B: b3}
	b2 := &B{A: a3}
	a2 := &A{B: b2}
	b1 := &B{A: a2}
	a := &A{B: b1}
	Set(a)
	return b3.V
}
