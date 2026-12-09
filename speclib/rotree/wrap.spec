// Opt-in contract for gno.land/p/nt/avl/rotree/v0.Wrap, used by realms that
// expose a read-only view of an internal AVL tree (e.g. r/nt/grc20reg/v0).
// Every clause is restated in oracle/rotree and run on the real GnoVM.

assume func rotree.Wrap(tree *avl.Tree, makeEntrySafeFn func(any) any) *rotree.ReadOnlyTree
  ensures result != nil
