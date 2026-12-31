// PKGPATH: gno.land/r/demo/objecthandedoutinsidealibraryclosure
package objecthandedoutinsidealibraryclosure

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

var f0 func()

func init() {
	b := x0
	f0 = b.Setter()
	b.N = 0
	x0 = b
}

func X() func() { return f0 }

// @ ensures result == 0
func F(cur realm) int { return x0.N }
