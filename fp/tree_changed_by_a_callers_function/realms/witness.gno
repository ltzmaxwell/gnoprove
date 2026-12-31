// PKGPATH: gno.land/r/demo/treechangedbyacallersfunction
package treechangedbyacallersfunction

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// @ requires Tree(t)
// @ ensures result != 2
func F(cur realm, t *avl.Tree, f func()) int {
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
