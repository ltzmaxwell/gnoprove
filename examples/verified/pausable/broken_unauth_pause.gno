package pausable

// controller is unexported: a zero value built outside would have no owner.
// @ invariant controller(c): c.owner != "" && c.ops >= 0
type controller struct {
	owner  address
	paused bool
	ops    int64
}

// @ ensures result ==> caller == old(c.owner) && !c.paused
func (c *controller) Unpause(caller address) bool {
	// BUG: missing caller == c.owner authorization check.
	c.paused = false
	return true
}
