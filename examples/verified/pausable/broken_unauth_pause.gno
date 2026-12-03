package pausable

// @ invariant Controller(c): c.owner != "" && c.ops >= 0 && (c.paused || !c.paused)
type Controller struct {
	owner  address
	paused bool
	ops    int64
}

// @ ensures result ==> caller == old(c.owner) && !c.paused
func (c *Controller) Unpause(caller address) bool {
	// BUG: missing caller == c.owner authorization check.
	c.paused = false
	return true
}
