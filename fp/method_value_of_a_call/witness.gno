package mvoc174

type T struct{}

func (t T) M() {}

// @ requires owns(*c)
// @ ensures owns(*c) && *c == 1
func mk(c *int) T {
	*c = 1
	return T{}
}

// @ ensures result == 0
func R() int {
	c := 0
	f := mk(&c).M
	_ = f
	return c
}
