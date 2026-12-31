// PKGPATH: gno.land/r/demo/halfwaypanicafteralibraryrange
package halfwaypanicafteralibraryrange

import (
	"gno.land/p/demo/num"
)

// @ invariant c != nil && acc(c.N) && c.N == 0
var c = &num.C{}

var stop = true

// @ ensures result == 0
func Total() int { return c.N }

func Do(cur realm, run func(func())) { run(Set) }

func Set() {
	c.Set()
	if stop {
		panic("x")
	}
	c = &num.C{}
}
