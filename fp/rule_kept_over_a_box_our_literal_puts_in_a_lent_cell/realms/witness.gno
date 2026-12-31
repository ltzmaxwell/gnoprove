// PKGPATH: gno.land/r/demo/rulekeptoveraboxourliteralputsinalentcell
package rulekeptoveraboxourliteralputsinalentcell

import (
	"gno.land/p/demo/num"
)

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

func G(cur realm) {
	h := &num.H{F: func(k *num.K) { a := &num.Box{}; k.Put(a); a.N = 0; x0 = a }}
	h.Go()
}

// @ ensures result == 0
func F(cur realm) int { return x0.N }
