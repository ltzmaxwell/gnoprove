package paramalias_types_ok

type A struct{ n int }
type B struct{ n string }

// A and B differ in shape, so a and b never share a field.
// @ requires owns(a.n) && owns(b.n)
// @ ensures res0 == 7
func bump(a *A, b *B) int {
	if a == nil || b == nil {
		panic("nil")
	}
	a.n = 7
	b.n = ""
	return a.n
}

// Hook makes bump an entry without the exported-name premises.
func Hook() func(a *A, b *B) int { return bump }
