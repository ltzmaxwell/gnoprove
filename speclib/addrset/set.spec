// An address set (p/moul/addrset or p/nt/addrset, both `addrset.Set`) from a
// client: amember is whether an address is in it and asize how many it holds,
// each address once. Opaque state; oracle/addrset_set runs every assumed
// clause below on the VM, against both packages.

// The set's own state, never looked inside.
predicate ASet(s *addrset.Set)

// Whether addr is in the set, and how many addresses it holds.
pure func amember(s *addrset.Set, addr address) bool
  requires acc(ASet(s), wildcard)

pure func asize(s *addrset.Set) int
  requires acc(ASet(s), wildcard)
  ensures  result >= 0

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about the two addrset packages.
assume func (s *addrset.Set) Add(addr address) bool
  requires acc(ASet(s))
  ensures  acc(ASet(s))
  ensures  amember(s, addr) && result == !old(amember(s, addr))
  ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
  ensures  asize(s) == old(asize(s)) + ite(result, 1, 0)

assume func (s *addrset.Set) Remove(addr address) bool
  requires acc(ASet(s))
  ensures  acc(ASet(s))
  ensures  !amember(s, addr) && result == old(amember(s, addr))
  ensures  forall b address :: {amember(s, b)} b != addr ==> amember(s, b) == old(amember(s, b))
  ensures  asize(s) == old(asize(s)) - ite(result, 1, 0)

assume pure func (s *addrset.Set) Has(addr address) bool
  requires acc(ASet(s), wildcard)
  ensures  result == amember(s, addr)

assume pure func (s *addrset.Set) Size() int
  requires acc(ASet(s), wildcard)
  ensures  result == asize(s)
