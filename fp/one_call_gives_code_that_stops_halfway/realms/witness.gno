// PKGPATH: gno.land/r/demo/onecallgivescodethatstopshalfway
package onecallgivescodethatstopshalfway

import (
	"gno.land/p/demo/num"
)

// @ invariant c != nil && acc(c.N) && c.N == 0
var c = &num.Box{}

// @ ensures result == 0
func Total() int { return c.N }

func two(f func()) (func(), int) { return f, 5 }

func F(cur realm, n int) {
	num.Try(two(func() {
		c.N = 5
		if n > 3 {
			panic("x")
		}
		c.N = 0
	}))
}
