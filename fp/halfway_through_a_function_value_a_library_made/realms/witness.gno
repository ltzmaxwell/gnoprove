// PKGPATH: gno.land/r/demo/halfwaythroughafunctionvaluealibrarymade
package halfwaythroughafunctionvaluealibrarymade

import "gno.land/p/demo/num"

// @ invariant total == 0
var total int
var stop = true

// @ ensures result == 0
func Total() int { return total }

func Set() {
	total = 5
	if stop {
		panic("x")
	}
	total = 0
}

func Do(cur realm) {
	f := num.Mk(Set)
	f()
}
