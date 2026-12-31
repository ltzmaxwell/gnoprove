// PKGPATH: gno.land/r/demo/exportedtreechangedwhileafunctionruns
package exportedtreechangedwhileafunctionruns

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var T *avl.Tree

// @ ensures result != 2
func F(cur realm, f func()) int {
	t := avl.NewTree()
	T = t
	f()
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
