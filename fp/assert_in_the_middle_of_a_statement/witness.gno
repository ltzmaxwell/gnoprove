package assertinthemiddleofastatement

type A struct{ n int }

// @ requires p != nil
// @ ensures *p == 2
func (a A) F(p *int) A {
	*p = 2
	return a
}

func T0() int {
	a := A{n: 1}
	k := 1
	return a.
		// @ assert k == 2
		F(&k).
		n
}
