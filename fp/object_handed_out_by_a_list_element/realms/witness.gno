// PKGPATH: gno.land/r/demo/objecthandedoutbyalistelement
package objecthandedoutbyalistelement

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

type hold struct{ b *num.Box }

func X() *num.Box {
	s := []*hold{{b: x0}}
	return s[0].b
}

// @ ensures result == 0
func F(cur realm) int { return x0.N }
