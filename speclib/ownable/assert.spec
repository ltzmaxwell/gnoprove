// AssertOwnedBy contract for p/nt/ownable/v0: panics unless o != nil and
// addr equals the current owner (complements ownable/owner).
use "ownable/owner"

assume func (o *ownable.Ownable) AssertOwnedBy(addr address)
  requires o != nil ==> acc(Owned(o), 1/4)
  ensures  o != nil ==> acc(Owned(o), 1/4)
  ensures  o != nil && addr == ownerOf(o)
