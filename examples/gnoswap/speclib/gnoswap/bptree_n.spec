// Constructor contract for p/nt/bptree/v0 NewBPTreeN(fanout).
// Mirrors shipped speclib/bptree/map.spec's NewBPTree32 contract.

assume func bptree.NewBPTreeN(fanout int) *bptree.BPTree
  ensures acc(BTree(result)) && acc(result.fanout) && result.fanout == fanout
  ensures forall k string :: {bstored(result, k)} bstored(result, k) == nil
