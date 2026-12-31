# avl: reads answer, and writes keep order, contents, size, height and balance

`gno.land/p/nt/avl/v0`'s read and write path, copied into `avl.gno` from
`corpus/gno.land/p/nt/avl/v0/avl_read.gno` (file blob `44bef14fd804`,
`git hash-object` to check). This is an
excerpt: it keeps the `Node` and `Tree` types and the twenty functions
the corpus file holds -- the read functions `Size`, `IsLeaf`, `Key`, `Has`,
`getLeftNode`, `getRightNode` and `Get`; the helpers `_copy`
and `maxInt8`; `NewNode`, `Node.Set`, `Node.Remove`, `rotateRight`,
`rotateLeft`, `calcBalance`, `balance` and `calcHeightAndSize`;
and `Tree.Set`, `Tree.Remove` and `Tree.Get`. The code is upstream's, but the `// @`
contracts are not: the upstream package has no `// @` lines, and every
contract here was written for the prover in this repo's annotated copy
`corpus/gno.land/p/nt/avl/v0`. Relative to that copy no clause was
weakened or removed: the corpus file's 898 `// @` lines are here unchanged,
and the only added lines are twenty `// @ nopanic`, one directly above each
`func`.
Comments are the corpus file's, unchanged, except the file's header comment, which names this excerpt. There is no `assume`, no `inhale`, no trusted clause
and no extra specification module: the three ghost helpers `heightFits`,
`memToSkew` and `skewToMem` are Viper methods in `speclib/avl/node.spec`,
not Gno code.

The certificate `certificate.json` says `verdict: PARTIAL`; its summary is
`20 of 20 functions proved on 180 raw Viper blocks (outside GnoVM core), 24
premises assumed that nothing checks; vacuity PASS/PASS; an excerpt of gno.land/p/nt/avl/v0, not the package`. It is
`PARTIAL` rather than `PROVED` because it covers an excerpt, not the package:
the summary names the 24 premises, and `assumed`, `notCovered`
and `refused` are empty. The 180 raw blocks are hints written in Viper inside the
source (170 are `assert`): the prover checks each one, and none is an `assume`
or `inhale`. Its vacuity fields are `contracts: PASS`,
`bodies: PASS`, `vacuous: []`, `unread: []`. The model caveats are the tool's
four: the generated Viper is a model of Gno; realms, gas and persistence are
not modelled; a proof is only as good as its specification; and this source
is an excerpt.

## What is proved

All twenty functions carry `// @ nopanic`, and the certificate lists all
twenty under `nopanic`: each call whose `requires` hold returns without
panicking (gas and the allocation limit are excluded, as for every nopanic
claim). This covers `_copy`'s explicit `panic("Why are you copying a value
node?")`: no caller reaches it on a leaf. `Has`, `Get`, `Set` and `Remove`
terminate by their `decreases` measure -- for trees that satisfy `Mem`, not
for arbitrary values; the other functions hold no loop and no recursive call.
Without the clause, a claim below would only say "if it returns" (see "Not
proved here").

- **If `Size` returns, then it returns the stored size**, and `0` on a nil
  node.
  `// @ ensures  node != nil ==> result == node.size`
  `// @ ensures  node == nil ==> result == 0`
- **If `IsLeaf` returns, then it says whether the node is a leaf**: true
  exactly when the stored height is 0.
  `// @ ensures  result == (node.height == 0)`
- **If `Key` returns, then it returns the stored key.**
  `// @ ensures  reads(node.key) && result == node.key`
- **If `getLeftNode` and `getRightNode` return, then they return the stored
  child pointer.**
  `// @ ensures  result == node.leftNode`
  `// @ ensures  result == node.rightNode`
- **If `Has` returns, then it answers whether the key is in the tree, and
  leaves the contents and values alone.**
  `// @ ensures  has == old(inTree(node, key))`
  `// @ ensures  forall k string :: {inTree(node, k)} inTree(node, k) == old(inTree(node, k))`
  `// @ ensures  forall k string :: {valueAt(node, k)} valueAt(node, k) == old(valueAt(node, k))`
  It also leaves the stored height, key and child pointers unchanged
  (`unchanged(H(node))`, `unchanged(NodeKey(node))`,
  `unchanged(NodeLeft(node))`, `unchanged(NodeRight(node))`), returns the
  half share and the ordering it was given, and terminates:
  `// @ decreases ite(node == nil, 0, H(node))`
- **If `Get` returns, then it finds the key and returns the value stored
  there** (its returned `index` is not constrained by this specification).
  `// @ ensures  exists == old(inTree(node, key))`
  `// @ ensures  exists ==> value == old(valueAt(node, key))`
  `// @ ensures  !exists ==> value == nil`
  It leaves every key and value where it found them
  (`inTree(node, k) == old(...)` and `valueAt(node, k) == old(...)` for every
  `k`), leaves `noNil` and the height, key and child pointers unchanged,
  returns the half share and the ordering, and terminates with the same
  measure:
  `// @ decreases ite(node == nil, 0, H(node))`
- **`NewNode` returns a fresh leaf with the given key and value.**
  `// @ ensures result != nil && owns(Mem(result)) && H(result) == 0 && S(result) == 1`
  `// @ ensures forall k string :: {inTree(result, k)} inTree(result, k) == (k == key)`
  `// @ ensures forall k string :: {valueAt(result, k)} valueAt(result, k) == ite(k == key, value, nil)`
  `// @ ensures sorted(result) && minKey(result) == key && maxKey(result) == key`
  `// @ ensures value != nil ==> noNil(result)`
- **If `Set` returns, then it inserts or updates the key, and keeps the
  order and the contents.** The answer is exact:
  `// @ ensures  updated == old(inTree(node, key))`
  The tree it returns holds the new key and every old key:
  `// @ ensures  forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == (k == key || old(inTree(node, k)))`
  and the values are the old ones except at the written key:
  `// @ ensures  forall k string :: {valueAt(newSelf, k)} valueAt(newSelf, k) == ite(k == key, value, old(valueAt(node, k)))`
  It is sorted, its min and max are the old ones or the new key, and it is
  nil-free when the input was:
  `// @ ensures  sorted(newSelf)`
  `// @ ensures  node == nil ==> minKey(newSelf) == key && maxKey(newSelf) == key`
  `// @ ensures  node != nil ==> minKey(newSelf) == ite(strLt(key, old(minKey(node))), key, old(minKey(node)))`
  `// @ ensures  node != nil ==> maxKey(newSelf) == ite(strLt(old(maxKey(node)), key), key, old(maxKey(node)))`
  `// @ ensures  value != nil && (node == nil || old(noNil(node))) ==> noNil(newSelf)`
  and it terminates on a well-formed tree:
  `// @ decreases ite(node == nil, 0, H(node))`
- **If `Set` returns, then its size and height are exact.** An update keeps
  the old height; an insert grows the size by one and the height by at most
  one:
  `// @ ensures  node != nil && updated ==> H(newSelf) == old(H(node))`
  `// @ ensures  node == nil ==> S(newSelf) == 1`
  `// @ ensures  node != nil ==> S(newSelf) == ite(updated, old(S(node)), old(S(node)) + 1)`
  `// @ ensures  node == nil ==> H(newSelf) == 0`
  `// @ ensures  node != nil ==> H(newSelf) <= old(H(node)) + 1`
  The proof rests on the room bound the caller owes:
  `// @ requires node == nil || S(node) < MaxSize()`
  The height bound is not owed, it is derived: the ghost method
  `heightFits` (a Viper method with a body in `speclib/avl/node.spec`,
  called from `// @raw heightFits(node)` in `Set`) proves
  `ensures acc(Mem(node), 1/4) && pow2(H(node)) <= S(node)`
  and `Set` then asserts `pow2Big(H(node))` and
  `// @ assert old[pre](H(node)) <= HCap()`. `pow2(h)` is `2^(h/2)`: the
  smaller child is at most one level below the taller, so two levels at
  least double the leaves; since every size is at most `MaxSize()`, every
  tree is under `124` (`HCap()`) high.
- **If `rotateRight` and `rotateLeft` return, then they keep the order and
  the contents, and hand back a `MemS` root.** A rotation is given its
  skewed child under `MemS` and returns one:
  `// @ ensures  result != nil && owns(MemS(result)) && HS(result) > 0`
  It holds the same keys and values:
  `// @ ensures  forall k string :: {inTreeS(result, k)} inTreeS(result, k) == old(inTreeS(node.leftNode, k) || inTree(node.rightNode, k))`
  `// @ ensures  forall k string :: {valueAtS(result, k)} valueAtS(result, k) == old(ite(inTreeS(node.leftNode, k), valueAtS(node.leftNode, k), valueAt(node.rightNode, k)))`
  Its size is the children's sum and its height within one of the skewed
  child's:
  `// @ ensures  SS(result) == old(SS(node.leftNode)) + old(S(node.rightNode))`
  `// @ ensures  HS(result) <= old(HS(node.leftNode)) + 1`
  `// @ ensures  SS(result) <= MaxSize()`
  The min and max move to the children's bounds:
  `// @ ensures  minKeyS(result) == old(minKeyS(node.leftNode))`
  `// @ ensures  maxKeyS(result) == old(maxKey(node.rightNode))`
  `rotateLeft` is the mirror, with `inTree` and `inTreeS` swapped.
- **If `balance` returns, then it hands back a `Mem` tree with the same
  contents, size, min and max, and a height within one of the skewed
  input's.** The gap is closed by returning under `Mem`:
  `// @ ensures  newSelf != nil && owns(Mem(newSelf))`
  `// @ ensures  sorted(newSelf)`
  `// @ ensures  S(newSelf) == old(SS(node))`
  `// @ ensures  H(newSelf) <= old(HS(node))`
  `// @ ensures  forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))`
  `// @ ensures  forall k string :: {valueAt(newSelf, k)} valueAt(newSelf, k) == old(valueAtS(node, k))`
  `// @ ensures  minKey(newSelf) == old(minKeyS(node))`
  `// @ ensures  maxKey(newSelf) == old(maxKeyS(node))`
- **If `calcBalance` returns, then it returns the stored height difference
  and changes nothing.**
  `// @ ensures  result == H(node.leftNode) - H(node.rightNode)`
  `// @ ensures  unchanged(H(node.leftNode))`
  `// @ ensures  unchanged(H(node.rightNode))`
  `// @ ensures  unchanged(S(node.leftNode))`
  `// @ ensures  unchanged(S(node.rightNode))`
- **If `calcHeightAndSize` returns, then it stores the max child height plus
  one, the children's sizes, and keeps the contents**, provided the sums fit
  in memory:
  `// @ ensures  node.size <= MaxSize()`
  `// @ ensures  node.size == S(node.leftNode) + S(node.rightNode)`
  `// @ ensures  node.height == maxH(node.leftNode, node.rightNode) + 1`
  The caller owes the room bound:
  `// @ requires S(node.leftNode) + S(node.rightNode) <= MaxSize()`
  `// @ requires maxH(node.leftNode, node.rightNode) + 1 <= 127`
  Both children's keys and values survive:
  `// @ ensures  forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old(inTree(node.leftNode, k))`
  `// @ ensures  sorted(node.leftNode) == old(sorted(node.leftNode)) && sorted(node.rightNode) == old(sorted(node.rightNode))`
- **If `Tree.Set` returns, then it updates the tree at the root**, with the
  same answer and contents at tree level, and the size and height move
  exactly as `Node.Set`'s do:
  `// @ ensures  updated == old(treeInTree(tree, key))`
  `// @ ensures  forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == (k == key || old(treeInTree(tree, k)))`
  `// @ ensures  forall k string :: {treeValueAt(tree, k)} treeValueAt(tree, k) == ite(k == key, value, old(treeValueAt(tree, k)))`
  `// @ ensures  value != nil && old(treeNoNil(tree)) ==> treeNoNil(tree)`
  `// @ ensures  treeSorted(tree)`
  `// @ ensures  treeSize(tree) == ite(updated, old(treeSize(tree)), old(treeSize(tree)) + 1)`
  `// @ ensures  treeHeight(tree) <= old(treeHeight(tree)) + 1`
  The room bound is the caller's:
  `// @ requires treeSize(tree) < MaxSize()`
- **If `Tree.Get` returns, then it returns the value stored at the key and
  changes nothing** -- not the contents, and not the size or height:
  `// @ ensures  result == old(treeValueAt(tree, key))`
  `// @ ensures  forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == old(treeInTree(tree, k))`
  `// @ ensures  forall k string :: {treeValueAt(tree, k)} treeValueAt(tree, k) == old(treeValueAt(tree, k))`
  `// @ ensures  treeSize(tree) == old(treeSize(tree))`
  `// @ ensures  treeHeight(tree) == old(treeHeight(tree))`

- **If `Node.Remove` returns, then it deletes exactly the key and leaves
  every other key and value where it was, with the subtree sorted and
  owned.** The answer is exact:
  `// @ ensures  removed == old(inTree(node, key))`
  `// @ ensures  removed ==> value == old(valueAt(node, key))`
  `// @ ensures  !removed ==> value == nil`
  `// @ ensures  !removed ==> newNode == node`
  and the contents and values are the old ones except at the deleted key:
  `// @ ensures  forall k string :: {inTree(newNode, k)} inTree(newNode, k) == (k != key && old(inTree(node, k)))`
  `// @ ensures  forall k string :: {valueAt(newNode, k)} valueAt(newNode, k) == ite(k == key, nil, old(valueAt(node, k)))`
  It is sorted and owned when non-nil, its size drops by one when the key was
  there, its height stays within one of the old height, and `noNil` is kept:
  `// @ ensures  newNode != nil ==> owns(Mem(newNode))`
  `// @ ensures  newNode != nil ==> sorted(newNode)`
  `// @ ensures  node != nil && removed ==> ite(newNode == nil, 0, S(newNode)) == old(S(node)) - 1`
  `// @ ensures  node != nil && newNode != nil ==> H(newNode) <= old(H(node))`
  `// @ ensures  node != nil && newNode != nil ==> H(newNode) >= old(H(node)) - 1`
  `// @ ensures  old(noNil(node)) ==> noNil(newNode)`
  The new leftmost key the recursive caller needs is exact: it is the
  subtree's least key when the deleted key was the old minimum, and `""`
  otherwise:
  `// @ ensures  node != nil && removed && old(minKey(node)) == key && newNode != nil ==> newKey == minKey(newNode)`
  `// @ ensures  !(node != nil && removed && old(minKey(node)) == key && newNode != nil) ==> newKey == ""`
  `// @ decreases ite(node == nil, 0, H(node))`
- **If `Tree.Remove` returns, then the tree has the same contents and values
  except at the deleted key, and its size drops by one** when the key was
  there; the height does not grow:
  `// @ ensures  removed == old(treeInTree(tree, key))`
  `// @ ensures  removed ==> value == old(treeValueAt(tree, key))`
  `// @ ensures  !removed ==> value == nil`
  `// @ ensures  forall k string :: {treeInTree(tree, k)} treeInTree(tree, k) == (k != key && old(treeInTree(tree, k)))`
  `// @ ensures  forall k string :: {treeValueAt(tree, k)} treeValueAt(tree, k) == ite(k == key, nil, old(treeValueAt(tree, k)))`
  `// @ ensures  treeSize(tree) == ite(removed, old(treeSize(tree)) - 1, old(treeSize(tree)))`
  `// @ ensures  treeHeight(tree) <= old(treeHeight(tree))`
  `// @ ensures  old(treeNoNil(tree)) ==> treeNoNil(tree)`

- **If `balance`, `Node.Set`, `Tree.Set`, `Node.Remove` or `Tree.Remove` returns, then the tree is
  balanced: at every inner node the left and right heights differ by at most
  one.** `Mem` is where the model says so, and `balance` hands the result
  back under it:
  `// @ ensures  newSelf != nil && owns(Mem(newSelf))`
  The shipped predicate's gap clause is
  `-1 <= H(n.leftNode) - H(n.rightNode)` and
  `H(n.leftNode) - H(n.rightNode) <= 1`.
  The twins close the other direction: `broken_balance_norotate` returns the
  left-heavy node unchanged and the `Mem` fold refuses it.

**Every function in the excerpt verifies, and `Set` and `Remove` are proved,
resting on `balance` and `calcHeightAndSize`.** The recursive `Set` copies the node,
recurses, folds the child as `MemS` and calls `balance`; `balance` restores
`Mem` and each rotation calls `calcHeightAndSize`. The tool proves
`calcHeightAndSize`'s size and height clauses -- with the capacity bound in
its contract -- so every caller inherits a proved size and height, not a
premise. `MaxSize()` is `2^62-1` and `HCap()` is `124`; the corpus tests
`testdata/avlsize_wrap.gno`, `testdata/avlheight_nosize.gno`,
`testdata/avlheight_norecurse.gno` and `testdata/avlheight_nofits.gno` pin
what happens when a caller breaks the room bound, the derivation skips a
child, or `Set` skips the derivation, and are named here rather than
twinned. The height bound is derived, not assumed: `heightFits` walks the
tree once and hands back `pow2(H(node)) <= S(node)`.

## What it rests on

The premise lists below are copied from the certificate. Its
`premisesTested` list is empty: no clause here has a VM oracle under
`oracle/`, so no premise is in the tested column.

Nothing checks these 24 premises. The first seven speak of what a caller stores
in the tree, the other seventeen are assumptions of the model:

- `nopanic: no any that (*Node).Get reads leads back to itself through pointers alone: the VM dies when it reads one`
- `nopanic: no any that (*Node).Remove reads leads back to itself through pointers alone: the VM dies when it reads one`
- `nopanic: no any that (*Node).Set reads leads back to itself through pointers alone: the VM dies when it reads one`
- `nopanic: no any that (*Tree).Get reads leads back to itself through pointers alone: the VM dies when it reads one`
- `nopanic: no any that (*Tree).Remove reads leads back to itself through pointers alone: the VM dies when it reads one`
- `nopanic: no any that (*Tree).Set reads leads back to itself through pointers alone: the VM dies when it reads one`
- `nopanic: no any that NewNode reads leads back to itself through pointers alone: the VM dies when it reads one`
- `separation: Mem(node) assumed to have no cycle and no shared node by (*Node).Get (a recursive predicate's unfoldings are distinct)`
- `separation: Mem(node) assumed to have no cycle and no shared node by (*Node).Has (a recursive predicate's unfoldings are distinct)`
- `separation: Mem(node) assumed to have no cycle and no shared node by (*Node).Remove (a recursive predicate's unfoldings are distinct)`
- `separation: Mem(node) assumed to have no cycle and no shared node by (*Node).Set (a recursive predicate's unfoldings are distinct)`
- `separation: Mem(tree.node) assumed to have no cycle and no shared node by (*Tree).Get (a recursive predicate's unfoldings are distinct)`
- `separation: Mem(tree.node) assumed to have no cycle and no shared node by (*Tree).Remove (a recursive predicate's unfoldings are distinct)`
- `separation: Mem(tree.node) assumed to have no cycle and no shared node by (*Tree).Set (a recursive predicate's unfoldings are distinct)`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).Get`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).Has`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).IsLeaf`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).Key`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).Remove`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).Set`
- `separation: node assumed disjoint from package state and from the other permissions of (*Node).Size`
- `separation: tree assumed disjoint from package state and from the other permissions of (*Tree).Get`
- `separation: tree assumed disjoint from package state and from the other permissions of (*Tree).Remove`
- `separation: tree assumed disjoint from package state and from the other permissions of (*Tree).Set`

A caller also owes the precondition on each function's `// @ requires` line.
These are upstream's code with contracts written for the prover in the
corpus copy. The caller must ensure:

- `(*Node).Size`: `// @ requires node != nil ==> reads(node.size)`.
- `(*Node).Has`: `// @ requires node != nil ==> acc(Mem(node), 1/2)` and
  `// @ requires node != nil ==> ordered(node, "", false, "", false)` -- a
  half share of the whole subtree, so reads can open it and the caller keeps
  the other half.
- `(*Node).Get`: the same two lines.
- `(*Node).Set`: `// @ requires node != nil ==> owns(Mem(node))` and
  `// @ requires node != nil ==> sorted(node)` -- the whole tree, because it
  rebuilds it -- plus the room bound
  `// @ requires node == nil || S(node) < MaxSize()`.
- `(*Tree).Set`: `// @ requires owns(TreeMem(tree))`,
  `// @ requires treeSorted(tree)` and
  `// @ requires treeSize(tree) < MaxSize()`.
- `(*Tree).Get`: `// @ requires acc(TreeMem(tree), 1/2)` and
  `// @ requires treeSorted(tree)` -- a half share, so the caller can still
  write the tree afterwards.
- `(*Node).Remove`: `// @ requires node != nil ==> owns(Mem(node))` and
  `// @ requires node != nil ==> sorted(node)` -- the whole subtree, because
  it rebuilds it, as `Set` does.
- `(*Tree).Remove`: `// @ requires owns(TreeMem(tree))` and
  `// @ requires treeSorted(tree)`.
- `(*Node).calcHeightAndSize`: `// @ requires owns(Mem(node.leftNode)) && owns(Mem(node.rightNode))`,
  `// @ requires node.leftNode != nil && node.rightNode != nil`, and the two
  room lines quoted above.
- The ghost methods `heightFits`, `memToSkew` and `skewToMem` (in
  `speclib/avl/node.spec`, called from `// @raw` lines): `heightFits` requires
  `acc(Mem(node), 1/4)` and returns it with `pow2(H(node)) <= S(node)`;
  `memToSkew` requires `node != nil && owns(Mem(node))`, `skewToMem`
  `node != nil && owns(MemS(node))` with
  `HS(node) > 0 ==> -1 <= BalS(node) && BalS(node) <= 1` -- the bridge that
  opens and closes the gap.
- The rotations and `calcBalance`/`balance`: the child predicates, the
  sortedness and the bound lines quoted in the body of `avl.gno`.

**Termination is proved FOR TREES THAT SATISFY `Mem`.** `Has` and `Get` are
recursive, and the measure that proves they stop is the height `H`. That
measure only falls while the tree is well formed, and `Mem` is where the
model says it is:

    (n.height > 0 ==> n.leftNode != nil && n.rightNode != nil &&
                      acc(Mem(n.leftNode)) && acc(Mem(n.rightNode)) &&
                      H(n.leftNode) < n.height && H(n.rightNode) < n.height)

`Set` uses the same measure (`decreases ite(node == nil, 0, H(node))`). The
last line rules a cycle out. The prover cannot see a cycle, because it
assumes the caller's `Mem`; a caller who builds one breaks the claim on the
VM: a node whose `leftNode` and `rightNode` are itself makes `Has` recurse on
the same node until `allocation limit exceeded` (`vm/cyclic/main.gno`).

The proof rests on the definitions of `Mem`, `H`, `S`, `inTree`, `valueAt`,
`sorted`, `minKey`, `maxKey` and `noNil` in the shipped `avl/node` module
(`// @ use "avl/node"`), which are definitions, not assumptions. There are
no callback contracts, no reentrancy entries and no reads assumed to be a
function.

## Not proved here

- **The `index` returned by `(*Node).Get`.** `Get`'s contract constrains
  `exists`, `value`, and key/value/shape preservation, and leaves the
  returned `index` unconstrained: a broken copy that corrupts `index` still
  verifies.
- **That a call returns, without `// @ nopanic`.** Without the clause the
  tool treats a panic as a path with nothing left to prove, so a body that
  always panics passes the same proof. `notproved_sizepanic.gno`
  is a seven-function read-only excerpt (corpus `4e41c407`) with no
  `nopanic` clause and `Size`'s
  `return node.size` replaced by `panic("size")`; `GNOPROVE_CACHE=off
  ./gnoprove -verify -vacuity docs/golden/avl/notproved_sizepanic.gno` still prints
  `verified 7 functions`, while on the VM that `Size` never returns. On
  `avl.gno` the `nopanic` clauses close this gap.
- **Gas and the allocation limit.** `nopanic` excludes both, so it says
  nothing about how much work a call does. Only `Has`, `Get`, `Set` and
  `Remove` carry a measure (`// @ decreases ite(node == nil, 0, H(node))`);
  every other function's `// @ decreases` line is empty.
- **That keys are visited in order.** The ordered iteration is
  `Iterate`/`IterateByOffset` in `avl_iterate.gno`, which is not part of this
  excerpt.
- **`-oracle` restated no contract.** It printed `expressed 0 contracts,
  skipped 9`: every clause names `reads`, `owns`, `acc`, `ordered`,
  `treeSorted` or another ghost, or samples a value it cannot sample, so it
  cannot turn one into a runnable check. The VM evidence is
  `vm/claims_test.gno`, written by hand; it is a test, not the proof.

## The broken twins

Each is `avl.gno` as it was before the twenty `// @ nopanic` lines (and
the header line naming them), with one small change and the other
contracts unchanged.
`expect.txt` records the method and the assertion each must fail on;
`want.frag` pins them for `run.sh`, and `gate.frag` pins the generated Viper
line that must carry the blame. Every twin fails exactly its own method and
only that method -- the excerpt itself verifies whole.

**`broken_balance_norotate.gno` -- balance leaves the left-heavy tree
alone.** The left-heavy branch `if balance > 1 {` becomes `if false {`, so a
node whose left subtree is two taller is returned unchanged (the twin also
drops the local `// @ assert` on the gap, which would otherwise fail first,
so the predicate's own gap clause is what the backend checks). The prover's
line:

    docs/golden/avl/broken_balance_norotate.gno: in Node_balance: [0] Folding Mem(node) might fail. Assertion H(n.Node_leftNode) - H(n.Node_rightNode) <= 1 might not hold. (broken_balance_norotate.vpr@1625.3--1625.22)

This is the twin the old page said no proof would catch: a balance that
returns the node unchanged keeps every key, value and order, and only the
`Mem` gap exposes it.

**`broken_get_height.gno` -- Get writes the height it promised to leave
alone.** In the inner-node branch of `Get`, before descending, the twin
bumps the stored height:

    if node.height < 127 {
        node.height = node.height + 1
    }

`Get` holds only `acc(Mem(node), 1/2)`, so the write itself is refused: the
half share is what makes the height a read-only field for this caller. The
prover's line:

    docs/golden/avl/broken_get_height.gno: in Node_Get: [0] Assignment might fail. There might be insufficient permission to access node.Node_height (broken_get_height.vpr@1118.9--1118.59)

On the VM (`vm/getwrites/main.gno`), the same lookup on a two-leaf tree:

    good:  root.height after Get 1 must be 1 / tree unchanged
    twin:  root.height after Get 2 must be 1 / tree changed

**`broken_recursion.gno` -- a missing leaf lets the lookup call itself.** The
leaf branch's `return false` becomes `return node.Has(key)`, so a lookup that
reaches a leaf which does not hold the key calls itself on the same node.
`Mem(node)` is folded at that point, so ownership is not the problem; the
measure is. The prover's line:

    docs/golden/avl/broken_recursion.gno: in Node_Has: [0] Method might not terminate. Termination measure might not decrease or might not be bounded. (broken_recursion.vpr@1029.5--1029.32)

On the VM (`vm/recursion/main.gno`), `Has(z)` on a tree without `z`:

    good:  Has(z) = false
    twin:  panic running expression main(): allocation limit exceeded

**`broken_get_wrong_answer.gno` -- Get reports "not found" for a key it
holds.** The found-leaf answer `return 0, node.value, true` becomes
`return 0, nil, false`. Nothing is written; the answer is simply wrong. The
prover's line:

    docs/golden/avl/broken_get_wrong_answer.gno: in Node_Get: [0] Postcondition of Node_Get might not hold. Assertion exists_g == old(inTree(node, key)) might not hold. (broken_get_wrong_answer.vpr@1091.11--1091.45)

On the VM (`vm/getwrong/main.gno`), `Get(a)` on a two-leaf tree:

    good:  Get(a) index 0 exists true / returns the stored value
    twin:  Get(a) index 0 exists false / returns a wrong answer

**`broken_get_writes_value.gno` -- Get erases the value it found.** On Get's
found-leaf path, before the fold that belongs to the return, the twin writes
`node.value = nil`. As with the height, the half share refuses the write.
The prover's line:

    docs/golden/avl/broken_get_writes_value.gno: in Node_Get: [0] Assignment might fail. There might be insufficient permission to access node.Node_value (broken_get_writes_value.vpr@1115.7--1115.30)

On the VM (`vm/getvalue/main.gno`):

    good:  Get(c) exists true returns 30 / the stored value is still there
    twin:  Get(c) exists true returns undefined / the stored value is gone

This twin used to verify: under the old full-ownership read contract, a Get
could erase a value and still be proved. Under the half share it cannot, so
this page claims values survive a read.

**`broken_set_drop.gno` -- Tree.Set computes the new node and drops it.** In
`Tree.Set` the twin keeps the returned `newnode` but assigns `tree.node` to
itself; the `Set` call consumed the subtree's permissions, so folding
`TreeMem(tree)` back fails. The prover's line:

    docs/golden/avl/broken_set_drop.gno: in Tree_Set_g: [0] Folding TreeMem(tree) might fail. There might be insufficient permission to access Mem(t.Tree_node) (broken_set_drop.vpr@1942.3--1942.26)

On the VM (`vm/setget/main.gno`), `Set(d, 40)` then `Get(d)`:

    good:  Get(d) returns 40 / Set stored the value
    twin:  Get(d) is empty / Set dropped the value

**`broken_set_wrong_side.gno` -- Node.Set sends an equal key down the left
side.** The inner descent's `if key < node.key` becomes
`if key <= node.key`, so a key equal to an inner node is inserted below it
instead of replacing the stored value. The prover's line:

    docs/golden/avl/broken_set_wrong_side.gno: in Node_Set_g: [0] Assert might fail. Assertion strLt(key, minKey(node_l.Node_rightNode)) might not hold. (broken_set_wrong_side.vpr@1822.14--1822.55)

On the VM (`vm/setwrong/main.gno`), `Set(b, 99)` on a tree whose inner node
is `b`:

    good:  Set(b,99) updated false / Get(b) exists true returns 99
    twin:  Set(b,99) updated false / Get(b) exists false returns undefined

There is no twin for the size or height claims: the room-bound cases live in
`testdata/` (`avlsize_wrap.gno` fails `node.size <= MaxSize()`,
`avlheight_nosize.gno` fails at the `Node_calcHeightAndSize(node_l)` call,
and `avlheight_norecurse.gno` adds a `heightFitsNoRight` ghost method that
skips the right child, so its `pow2(node.Node_height) <= node.Node_size`
assert fails), and the claims are positive postconditions on `avl.gno`
rather than wrong-code twins.

## Reproduce

The prover takes one run at a time; `run.sh`'s `acquire`/`release` does the
lock. The certificate was issued with `-z3 $HOME/.gnoprove/z3/bin`
(z3 5.3.3); the commands below omit the flag for brevity and accept it
before the file.

```sh
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/avl.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_balance_norotate.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_get_height.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_recursion.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_get_wrong_answer.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_get_writes_value.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_set_drop.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/broken_set_wrong_side.gno
GNOPROVE_CACHE=off ./gnoprove -verify -vacuity docs/golden/avl/notproved_sizepanic.gno
GNOPROVE_CACHE=off ./gnoprove -oracle docs/golden/avl/avl.gno
GNOPROVE_CACHE=off ./gnoprove -cert docs/golden/avl/certificate.json -pkgpath gno.land/p/nt/avl/v0 -excerpt docs/golden/avl/avl.gno
GNOPROVE_CACHE=off ./gnoprove -recheck docs/golden/avl/certificate.json docs/golden/avl/avl.gno
```

The VM evidence is Gno code. `vm/claims_test.gno` is a Gno test filed beside
`avl.gno`; each program is one `main` package run against the good code and
against a second version of it, with `package avl` rewritten to `package
main` so `gno run` can execute it (the code is otherwise the file on this
page).

```sh
GNO=/path/to/gno   # a gnolang/gno checkout
BIN=$(mktemp -d)/gno   # go build -C "$GNO" -o "$BIN" ./gnovm/cmd/gno
R=docs/golden/avl
# claims_test.gno: package avl beside avl.gno
D=$(mktemp -d) && cp $R/avl.gno "$D/avl.gno" && cp $R/vm/claims_test.gno "$D/" &&
  printf 'module = "gno.land/p/gnoprove/golden/avltest"\n\ngno = "0.9"\n' > "$D/gnomod.toml" &&
  (cd "$D" && GNOROOT=$GNO $BIN test -v .) && rm -rf "$D"
# one twin program, run twice
vm() { D=$(mktemp -d) &&
  sed 's/^package avl$/package main/' "$1" > "$D/avl.gno" &&
  cp "$2" "$D/main.gno" &&
  printf 'module = "gno.land/p/gnoprove/golden/avlrun"\n\ngno = "0.9"\n' > "$D/gnomod.toml" &&
  (cd "$D" && GNOROOT=$GNO $BIN run .); rm -rf "$D"; }
vm $R/avl.gno $R/vm/getwrites/main.gno
vm $R/broken_get_height.gno $R/vm/getwrites/main.gno
vm $R/avl.gno $R/vm/recursion/main.gno
vm $R/broken_recursion.gno $R/vm/recursion/main.gno
vm $R/avl.gno $R/vm/getwrong/main.gno
vm $R/broken_get_wrong_answer.gno $R/vm/getwrong/main.gno
vm $R/avl.gno $R/vm/getvalue/main.gno
vm $R/broken_get_writes_value.gno $R/vm/getvalue/main.gno
vm $R/avl.gno $R/vm/setget/main.gno
vm $R/broken_set_drop.gno $R/vm/setget/main.gno
vm $R/avl.gno $R/vm/setwrong/main.gno
vm $R/broken_set_wrong_side.gno $R/vm/setwrong/main.gno
# a cyclic tree: the precondition is ignored on purpose
vm $R/avl.gno $R/vm/cyclic/main.gno
```

The last run prints `panic running expression main(): allocation limit
exceeded`, with a stack trace that repeats `getRightNode().Has` on the same
node: the height measure never decreases on a cyclic tree.

## Tool

```
gnoprove 0.0.0-dev
image ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
carbon sha256:89ee98b4e6eec2038a11b79f623702288a57335dd3619b795242c8a4b24d87d3
z3 5.3.3 (-z3 $HOME/.gnoprove/z3/bin)
```
