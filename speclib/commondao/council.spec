// A p/nt/commondao CommonDAO as a client realm reads it: its ID, and its
// council through the read-only view Council hands out, whose Has answers
// membership of the DAO's own council set (addrset/set's amember over a
// p/nt/addrset Set). oracle/commondao runs every assumed clause on the VM.

use "addrset/set"

// Everything below is ASSUMED, not checked.
assume pure func (dao commondao.CommonDAO) ID() uint64
  ensures result == dao.id

// The view reads the DAO's council set, the same object, never a copy.
assume func (dao commondao.CommonDAO) Council() *addrset.ReadonlySet
  ensures acc(result.set, wildcard) && result.set == dao.council

assume pure func (r addrset.ReadonlySet) Has(addr address) bool
  requires acc(ASet(r.set), wildcard)
  ensures  result == amember(r.set, addr)
