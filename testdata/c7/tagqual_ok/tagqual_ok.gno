package tagqual_ok

import "gno.land/p/nt/avl/v0"

type avl_Tree struct{ n int }

// @ nopanic
func Use() int {
	var x any = &avl_Tree{n: 1}
	_ = x.(*avl_Tree)
	return 1
}

// @ ensures res0 == false
func Ok() bool {
	var x any = &avl_Tree{n: 1}
	_, ok := x.(*avl.Tree)
	return ok
}
