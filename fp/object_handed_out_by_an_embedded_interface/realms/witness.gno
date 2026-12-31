// PKGPATH: gno.land/r/demo/objecthandedoutbyanembeddedinterface
package objecthandedoutbyanembeddedinterface

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

type Getter interface{ get() *num.Box }

type hold struct{ b *num.Box }

// @ requires h != nil && acc(h.b)
// @ ensures acc(h.b)
func (h *hold) get() *num.Box { return h.b }

type S struct{ Getter }

func X() *num.Box {
	s := S{&hold{x0}}
	return s.get()
}

// @ ensures result == 0
func F(cur realm) int { return x0.N }
