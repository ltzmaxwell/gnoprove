// PKGPATH: gno.land/r/demo/partpromoted
package partpromoted

import "gno.land/p/demo/num"

// @ invariant g != nil && owns(g.E) && g.E.N == 0
var g = &num.P{}

var Kept *num.E

func init() {
	p := &num.P{}
	Kept = p.Out()
	p.E = num.E{}
	g = p
}

// @ ensures result == 0
func Read(cur realm) int { return g.E.N }
