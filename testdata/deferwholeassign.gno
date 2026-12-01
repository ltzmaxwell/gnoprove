package deferwholeassign

type Counter struct{ n int }

// The deferred literal is translated in place. Its whole-struct assignment
// writes the one box the pointer names, so Gno returns 5: claiming it still
// holds 0 must fail.
// @ ensures res0 == 0
func deferWholeAssign() (res0 int) {
	var c Counter
	pc := &c
	defer func() {
		c = Counter{n: 5}
		res0 = pc.n
	}()
	return
}
