// Extends bptree/set with Iterate(start, end, cb) for B+ tree key scans
// (e.g. r/aib/ibc/core.Relayers) and unsafe.OriginCaller() for relayer checks.

use "bptree/set"

contract BSetIterCb(t *bptree.BPTree, start string, end string, k string, value any) bool
  requires true
  ensures  true

assume func (t *bptree.BPTree) Get(k string) any
  requires t != nil && acc(BSetTree(t), 1/4)
  ensures  acc(BSetTree(t), 1/4)
  ensures  (result != nil) == inBSet(t, k)

assume func (t *bptree.BPTree) Iterate(start string, end string, cb bptree.IterCbFn) bool
  requires t != nil && acc(BSetTree(t), 1/2)
  requires cb is BSetIterCb(t, start, end)
  ensures  acc(BSetTree(t), 1/2)
  ensures  bsetSize(t) == old(bsetSize(t))
  ensures  forall j string :: {inBSet(t, j)} inBSet(t, j) == old(inBSet(t, j))
