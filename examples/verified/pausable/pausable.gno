package pausable

const maxInt64 = 9223372036854775807

// controller is unexported: a zero value built outside would have no owner.
// @ invariant controller(c): c.owner != "" && c.ops >= 0
type controller struct {
	owner  address
	paused bool
	ops    int64
}

// @ requires owner != ""
// @ ensures  result != nil && result.owner == owner && !result.paused && result.ops == 0
func NewController(owner address) *controller {
	return &controller{owner: owner}
}

// @ ensures result ==> caller == old(c.owner) && c.paused
// @ ensures !result ==> c.paused == old(c.paused) && c.owner == old(c.owner)
func (c *controller) Pause(caller address) bool {
	if caller != c.owner {
		return false
	}
	c.paused = true
	return true
}

// @ ensures result ==> caller == old(c.owner) && !c.paused
// @ ensures !result ==> c.paused == old(c.paused) && c.owner == old(c.owner)
func (c *controller) Unpause(caller address) bool {
	if caller != c.owner {
		return false
	}
	c.paused = false
	return true
}

// @ ensures result ==> caller == old(c.owner) && c.owner == nextOwner
// @ ensures !result ==> c.owner == old(c.owner)
func (c *controller) TransferOwnership(caller, nextOwner address) bool {
	if caller != c.owner || nextOwner == "" {
		return false
	}
	c.owner = nextOwner
	return true
}

// @ ensures result ==> !old(c.paused) && c.ops == old(c.ops) + 1
// @ ensures !result ==> c.ops == old(c.ops)
func (c *controller) Execute() bool {
	if c.paused || c.ops == maxInt64 {
		return false
	}
	c.ops++
	return true
}
