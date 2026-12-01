package capturedbox

// A whole-struct assignment inside a lifted literal writes into the box the
// literal captured, not a fresh object. The literal has no contract, so
// nothing here claims its effect; the golden pins that the write goes into
// the box rather than rebinding the captured name.

type Box struct{ n int }

func capturedWholeAssign() (res int) {
	var c Box
	pc := &c
	f := func() { c = Box{n: 5} }
	f()
	res = pc.n
	return
}

// The deferred literal runs in place, so the same write is observed
// directly through the pointer.
// @ ensures res == 5
func capturedWholeAssignDefer() (res int) {
	var c Box
	pc := &c
	defer func() {
		c = Box{n: 5}
		res = pc.n
	}()
	return
}
