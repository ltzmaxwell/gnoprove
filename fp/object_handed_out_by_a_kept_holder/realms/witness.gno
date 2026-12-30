// PKGPATH: gno.land/r/demo/objecthandedoutbyakeptholder
package objecthandedoutbyakeptholder

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

type Hold struct{ b *num.Box }

func X() *Hold { return &Hold{x0} }

// @ requires h != nil && acc(h.b)
func Open(h *Hold) *num.Box { return h.b }

// @ ensures result == 0
func F(cur realm) int { return x0.N }
