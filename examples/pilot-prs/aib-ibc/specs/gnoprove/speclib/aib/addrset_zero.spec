// Client model for zero-value-initialized `addrset.Set` (gno.land/p/moul/addrset/v0)
// keyed directly on its concrete `s.tree` heap field so structs embedding
// `members addrset.Set` by value (e.g. `p/aib/authority/v0.Authority`) can be
// constructed via `&Authority{}` without a separate constructor predicate.

pure func amember(s *addrset.Set, addr address) bool
  requires s != nil && acc(s.tree, wildcard)

pure func asize(s *addrset.Set) int
  requires s != nil && acc(s.tree, wildcard)
  ensures  result >= 0

assume func (s *addrset.Set) Add(addr address) bool
  requires s != nil && acc(s.tree)
  ensures  acc(s.tree)
  ensures  amember(s, addr)
  ensures  result == !old(amember(s, addr))
  ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
  ensures  asize(s) == old(asize(s)) + ite(result, 1, 0)
  ensures  asize(s) >= 1

assume func (s *addrset.Set) Remove(addr address) bool
  requires s != nil && acc(s.tree)
  ensures  acc(s.tree)
  ensures  !amember(s, addr)
  ensures  result == old(amember(s, addr))
  ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
  ensures  asize(s) == old(asize(s)) - ite(result, 1, 0)

assume pure func (s *addrset.Set) Has(addr address) bool
  requires s != nil && acc(s.tree, wildcard)
  ensures  result == amember(s, addr)

assume pure func (s *addrset.Set) Size() int
  requires s != nil && acc(s.tree, wildcard)
  ensures  result == asize(s)

assume func (s *addrset.Set) Tree() avl.ITree
  requires s != nil && acc(s.tree, 1/4)
  ensures  acc(s.tree, 1/4)
  ensures  result != nil

contract ITreeIterCb(t avl.ITree, start string, end string, key string, value any) bool
  requires true
  ensures  true

assume func (t avl.ITree) Iterate(start string, end string, cb avl.IterCbFn) bool
  requires t != nil
  requires cb is ITreeIterCb(t, start, end)
  ensures  true
