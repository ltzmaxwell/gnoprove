package tagqual

import "gno.land/p/nt/avl/v0"

type avl_Tree struct{ n int }

// VM: x holds a *avl_Tree, not a *avl.Tree, so the assertion panics.
// @ nopanic
func Use() int {
	var x any = &avl_Tree{n: 1}
	_ = x.(*avl.Tree)
	return 1
}

// Review a11b: the comma-ok form, false on the VM.
// @ ensures res0 == true
func Ok() bool {
	var x any = &avl_Tree{n: 1}
	_, ok := x.(*avl.Tree)
	return ok
}
