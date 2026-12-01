package invnil

type C struct{ n int }

// @ invariant C: c.n >= 0

// @ requires c != nil
// @ nopanic
func (c *C) Get() int { return c.n }

// A non-nil receiver meets Get's condition.
// @ nopanic
func G() int {
	c := &C{n: 1}
	return c.Get()
}

// A nil receiver fails it, for that reason alone.
// @ nopanic
func F() int {
	var c *C
	return c.Get()
}
