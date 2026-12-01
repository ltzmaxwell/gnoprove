# golden: avl
prove -verify -vacuity $Z3FLAG docs/golden/avl/avl.gno
provemsg -verify $Z3FLAG docs/golden/avl/broken_balance_norotate.gno 'fold acc(Mem(node))'
provemsg -verify $Z3FLAG docs/golden/avl/broken_get_height.gno 'node.Node_height := wrapI8'
provemsg -verify $Z3FLAG docs/golden/avl/broken_recursion.gno 'tmp0 := Node_Has(node, key)'
provemsg -verify $Z3FLAG docs/golden/avl/broken_get_wrong_answer.gno 'ensures exists_g == old(inTree(node, key))'
provemsg -verify $Z3FLAG docs/golden/avl/broken_get_writes_value.gno 'node.Node_value := null'
provemsg -verify $Z3FLAG docs/golden/avl/broken_set_drop.gno 'fold acc(TreeMem(tree))'
provemsg -verify $Z3FLAG docs/golden/avl/broken_set_wrong_side.gno 'assert strLt(key, minKey(node_l.Node_rightNode))'
./gnoprove -recheck docs/golden/avl/certificate.json $Z3FLAG docs/golden/avl/avl.gno
# notproved_sizepanic.gno verifies by design (README: Not proved here)
