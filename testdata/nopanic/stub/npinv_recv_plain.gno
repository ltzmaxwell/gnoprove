package invplain

type C struct{ n int }

// @ invariant C: c.n >= 0

// Unconditional nopanic on a *C that reads c.n: a nil c panics, so it fails.
// @ nopanic
func (c *C) Get() int { return c.n }
