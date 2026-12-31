package paramalias_tree_objects

import "gno.land/p/nt/avl/v0"
// @ use "avl/objects" T
type T struct{ n int }
// @ requires owns(TreeOf_T(t))
// @ ensures result
func F(t *avl.Tree) bool {
	return t != nil || t == nil
}
