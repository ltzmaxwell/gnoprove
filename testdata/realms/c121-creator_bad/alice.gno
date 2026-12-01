// PKGPATH: gno.land/r/demo/alice

package alice

import "gno.land/p/demo/peter"

var Closure func()

// Run is the bad pattern: alice creates the closure, but it captures a
// pointer peter's exported function returned, so the closure writes another
// realm's object under alice's authority. The literal's write check asserts
// rlm(...) == 1 and has no captured-at-creation inhale to discharge it.
func Run(cur realm) {
	o := peter.New()
	Closure = func() {
		o.N = 5
	}
	Closure()
}
