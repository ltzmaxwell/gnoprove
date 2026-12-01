package invguard

type C struct{ n int }

// @ invariant C: c.n >= 0

// The smallest case made nil-safe: verifies on the guarded invariant grant alone.
// @ nopanic
func (c *C) Get() int {
	if c == nil {
		return 0
	}
	return c.n
}
