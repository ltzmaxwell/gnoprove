package dlok

import "x/lib"

// @ ensures acc(res0.X) && res0.X == 1
func mkFresh() *lib.T {
	q := &lib.T{}
	q.X = 1
	return q
}

/*@
contract MkFresh() *lib.T
  requires true
  ensures acc(result.X) && result.X == 1
@*/

// @ ensures res0 == 1
func noop() int {
	return 1
}

// @ requires cb is MkFresh
// @ ensures res0 == 1
func use(cb func() *lib.T) int {
	r := cb()
	return r.X
}

// (i) a deferred contracted own function that changes nothing the result reaches.
// @ ensures res0 == 1
func LitFresh() int {
	return use(func() *lib.T {
		defer noop()
		return mkFresh()
	})
}

// (ii) a deferred opaque call after a plain int was computed.
// @ ensures res0 == 1
func IntBefore() int {
	n := 1
	defer lib.Fire()
	return n
}
