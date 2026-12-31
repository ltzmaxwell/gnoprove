package paramalias_btree_objects

import "gno.land/p/nt/bptree/v0"
// @ use "bptree/map"
// @ requires owns(BTree(t))
// @ ensures result
func F(t *bptree.BPTree) bool {
	return t != nil || t == nil
}
