package captureboxed

// A struct whose address is taken lives in its box. A literal that captures
// it holds that box, so its writes are visible through the pointer taken
// elsewhere, and a call through the capture reaches the one object.

type Counter struct{ n int }

// The receiver of a pointer-receiver method is the box, not a copy.
// @ requires acc(c.n)
// @ ensures  acc(c.n)
func (c *Counter) Inc() { c.n = c.n + 1 }

// The closure writes the captured struct inside a call, and the pointer
// local reads the same box afterwards.
func capturedField() (res int) {
	var c Counter
	pc := &c
	f := func() { c.n = c.n + 3 }
	f()
	res = pc.n
	return
}

// A pointer-receiver method on the captured struct.
func capturedMethod() (res int) {
	var c Counter
	pc := &c
	f := func() {
		c.Inc()
		c.Inc()
	}
	f()
	res = pc.n
	return
}

// Two literals capture one box: each environment holds a share of its
// fields, and a call lends the sibling's share.
func capturedShared() (res int) {
	var c Counter
	pc := &c
	f := func() { c.n = c.n + 1 }
	g := func() { c.n = c.n + 2 }
	f()
	g()
	res = pc.n
	return
}

// The one call whose effect is known: a deferred literal runs in place, so
// the field it writes is the field the result is read from.
// @ ensures res == 1
func capturedDefer() (res int) {
	var c Counter
	pc := &c
	defer func() {
		c.n = c.n + 1
		res = pc.n
	}()
	return
}
