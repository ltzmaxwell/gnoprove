// PKGPATH: gno.land/r/demo/treechangedbyacallersmethod
package treechangedbyacallersmethod

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type Runner interface{ Run() }

// @ requires Tree(t)
// @ ensures result != 2
func F(cur realm, t *avl.Tree, r Runner) int {
	r.Run()
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
