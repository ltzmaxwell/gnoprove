package ownable

// @ use "std/realm"
// @ use "std/address"

// @ ensures result != nil && acc(result.owner) && result.owner == addr
func NewWithAddress(addr address) *Ownable

// @ requires o != nil ==> acc(o.owner, 1/4)
// @ ensures  o != nil ==> acc(o.owner, 1/4)
// @ ensures  result == (o != nil && addr == o.owner)
func (o *Ownable) OwnedBy(addr address) bool

// @ requires o != nil ==> acc(o.owner, 1/4)
// @ ensures  o != nil ==> acc(o.owner, 1/4)
// @ ensures  o != nil && addr == o.owner
func (o *Ownable) AssertOwnedBy(addr address)

// @ requires o != nil ==> acc(o.owner)
// @ ensures  o != nil ==> acc(o.owner)
// @ ensures  result == nil ==> o != nil && callerOf(rlm) == old(o.owner) && o.owner == newOwner && newOwner.IsValid()
// @ ensures  result != nil && o != nil ==> o.owner == old(o.owner)
func (o *Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error

// @ requires o != nil ==> acc(o.owner)
// @ ensures  o != nil ==> acc(o.owner)
// @ ensures  result == nil ==> o != nil && callerOf(rlm) == old(o.owner) && o.owner == ""
// @ ensures  result != nil && o != nil ==> o.owner == old(o.owner)
func (o *Ownable) DropOwnership(_ int, rlm realm) error

// @ requires o != nil ==> acc(o.owner, 1/4)
// @ ensures  o != nil ==> acc(o.owner, 1/4)
// @ ensures  o == nil ==> result == ""
// @ ensures  o != nil ==> result == o.owner
func (o *Ownable) Owner() address
