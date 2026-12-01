package invok

type C struct{ n int }

// @ invariant C: c.n >= 0

// No author ticket for c.n: the guarded invariant grant alone covers c.n once c != nil.
// @ requires c != nil
// @ nopanic
func (c *C) Get() int { return c.n }
