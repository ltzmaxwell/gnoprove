// PKGPATH: gno.land/r/t307/rw
package rw

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"
type S struct{ *avl.Tree }

// Set through an embedded tree is checked like t.Set, not on the wrapper.
// @ requires t != nil && acc(Tree(t))
// @ nopanic
func Put(cur realm, t *avl.Tree) {
	s := &S{Tree: t}
	s.Set("k", int64(1))
}
