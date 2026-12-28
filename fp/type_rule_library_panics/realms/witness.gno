// PKGPATH: gno.land/p/demo/trlp139
package trlp139

import "gno.land/p/demo/emit"

// @ invariant T(t): t.n == 0
type T struct{ n int }

// @ requires t != nil
// @ ensures result == 0
func Look(t *T) int { return t.n }

func Mk() {
	c := &T{}
	defer func() { c.n = 5 }()
	emit.Emit(c)
}
