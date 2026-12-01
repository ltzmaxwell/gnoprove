package demo

// A contract nothing can satisfy. Verification reports success for it --
// there is no execution to find a fault in -- so only the vacuity check
// tells the difference between "proved" and "proved of nothing".

type Cell struct{ n int }

// Two full permissions to one location: no caller can hold them.
// @ requires acc(c.n) && acc(c.n)
// @ ensures  acc(c.n) && c.n == 1
func unreachable(c *Cell) {
	c.n = 1
}

// The same claim under a contract that can be met.
// @ requires acc(c.n)
// @ ensures  acc(c.n) && c.n == 1
func reachable(c *Cell) {
	c.n = 1
}
