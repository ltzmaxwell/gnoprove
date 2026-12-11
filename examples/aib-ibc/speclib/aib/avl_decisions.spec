// Model for *avl.Tree storing *Decision pointers in gno.land/p/aib/decisions/v0.
// Overrides the implied avl/ledger balance-sheet contracts for (t *avl.Tree).

predicate DecTree(t *avl.Tree)

pure func decHas(t *avl.Tree, k string) bool
  requires t != nil && acc(DecTree(t), wildcard)

pure func decObj(t *avl.Tree, k string) *Decision
  requires t != nil && acc(DecTree(t), wildcard)
  ensures  !decHas(t, k) ==> result == nil
  ensures  decHas(t, k) ==> result != nil
  ensures  result != nil ==> isT_Decision(result)

pure func decSize(t *avl.Tree) int
  requires t != nil && acc(DecTree(t), wildcard)
  ensures  result >= 0

assume func (t *avl.Tree) Set(k string, value any) bool
  requires t != nil && acc(DecTree(t))
  requires value != nil
  ensures  acc(DecTree(t))
  ensures  decHas(t, k) && decObj(t, k) == value
  ensures  forall j string :: {decObj(t, j)} j != k ==> decHas(t, j) == old(decHas(t, j)) && decObj(t, j) == old(decObj(t, j))
  ensures  result == old(decHas(t, k))
  ensures  decSize(t) == old(decSize(t)) + ite(old(decHas(t, k)), 0, 1)

assume func (t *avl.Tree) Get(k string) any
  requires t != nil && acc(DecTree(t), 1/4)
  ensures  acc(DecTree(t), 1/4)
  ensures  result == decObj(t, k)

assume func (t *avl.Tree) Size() int
  requires t != nil && acc(DecTree(t), 1/4)
  ensures  acc(DecTree(t), 1/4)
  ensures  result == decSize(t)

contract DecIterCb(t *avl.Tree, start string, end string, k string, value any) bool
  requires t != nil && acc(DecTree(t), 1/4)
  requires decHas(t, k) && decObj(t, k) == value && value != nil && isT_Decision(value)
  ensures  acc(DecTree(t), 1/4)

contract DecRevIterCb(t *avl.Tree, start string, end string, k string, value any) bool
  requires t != nil && acc(DecTree(t), 1/4)
  requires decHas(t, k) && decObj(t, k) == value && value != nil && isT_Decision(value)
  ensures  acc(DecTree(t), 1/4)

assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
  requires t != nil && acc(DecTree(t), 1/4)
  requires cb is DecIterCb(t, start, end)
  ensures  acc(DecTree(t), 1/4)
  ensures  decSize(t) == old(decSize(t))
  ensures  forall j string :: {decObj(t, j)} decHas(t, j) == old(decHas(t, j)) && decObj(t, j) == old(decObj(t, j))

assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
  requires t != nil && acc(DecTree(t), 1/4)
  requires cb is DecRevIterCb(t, start, end)
  ensures  acc(DecTree(t), 1/4)
  ensures  decSize(t) == old(decSize(t))
  ensures  forall j string :: {decObj(t, j)} decHas(t, j) == old(decHas(t, j)) && decObj(t, j) == old(decObj(t, j))
