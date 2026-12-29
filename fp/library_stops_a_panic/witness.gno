package lsap163

import "gno.land/p/aeddi/panictoerr/v0"

// @ invariant total == 0
var total int

func Do(cur realm, n int) {
	panictoerr.PanicToError(func() {
		total = n
		if n > 3 {
			panic("too big")
		}
		total = 0
	})
}

// @ ensures result == 0
func Total() int { return total }
