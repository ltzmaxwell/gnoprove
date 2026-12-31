package paramalias_tree_values

import "gno.land/p/nt/avl/v0"
// @ use "avl/ledger"
// @ requires owns(Tree(t))
// @ ensures result >= 0
func F(t *avl.Tree) int64 {
	v := t.Get("a")
	if v == nil { return 0 }
	n, _ := v.(int64)
	return n
}
