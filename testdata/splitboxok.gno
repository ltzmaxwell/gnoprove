package splitboxok

type Counter struct{ n int }

// The assignment writes the one box the pointer names, so the value read
// back through the pointer is 5, as in Gno.
// @ ensures res0 == 5
func splitBoxNewOK() (res0 int) {
	var c Counter
	pc := &c
	_ = pc
	c = Counter{n: 5}
	res0 = pc.n
	return
}

// The deferred literal runs in place, and the box keeps its identity there
// too: the whole-struct write is observed through the pointer.
// @ ensures res0 == 5
func deferredWholeAssignOK() (res0 int) {
	var c Counter
	pc := &c
	defer func() {
		c = Counter{n: 5}
		res0 = pc.n
	}()
	return
}
