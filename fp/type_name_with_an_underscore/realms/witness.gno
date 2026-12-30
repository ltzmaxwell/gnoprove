// PKGPATH: gno.land/r/demo/typenamewithanunderscore
package typenamewithanunderscore

import "gno.land/p/demo/num"

type o_x struct{ in *num.Box }

func (o o_x) G() *num.Box { return o.in }

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

func X() o_x { return o_x{x0} }

// @ ensures result == 0
func F(cur realm) int {
	return x0.N
}
