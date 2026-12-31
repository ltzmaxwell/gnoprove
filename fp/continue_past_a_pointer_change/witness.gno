package continuepastapointerchange

type T struct{ x int }

var g, h T

// @ ensures result == 5
func F(c bool) int {
	g.x = 0
	p := &g
	i := 0
	// @ invariant 0 <= i && i <= 1 && (i == 1 ==> g.x == 5)
	for ; i < 1; p.x = 5 {
		i++
		p = &h
		if c {
			continue
		}
		p = &g
	}
	return g.x
}
