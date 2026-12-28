package aofc175

type U struct{ n int }

// @ requires owns(*c) && 0 <= *c && *c < 100
// @ ensures owns(*c) && *c == old(*c) + 1 && result != nil && owns(result.n)
func mk(c *int) *U {
	*c++
	return &U{}
}

// @ ensures result == 2
func R() int {
	c := 0
	p := &mk(&c).n
	*p = 1
	return c
}
