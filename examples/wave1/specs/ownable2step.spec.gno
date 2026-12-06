package ownable2step

// @ use "std/realm"
// @ use "std/address"

// @ ensures result != nil && acc(result.owner) && acc(result.pendingOwner)
// @ ensures result.owner == addr && result.pendingOwner == ""
func NewWithAddress(addr address) *Ownable2Step

// @ requires o != nil && acc(o.owner, 1/2) && acc(o.pendingOwner)
// @ ensures  acc(o.owner, 1/2) && acc(o.pendingOwner)
// @ ensures  o.owner == old(o.owner)
// @ ensures  result == nil ==> callerOf(rlm) == old(o.owner) && o.pendingOwner == newOwner && newOwner.IsValid()
// @ ensures  result != nil ==> o.pendingOwner == old(o.pendingOwner)
func (o *Ownable2Step) TransferOwnership(_ int, rlm realm, newOwner address) error

// @ requires o != nil && acc(o.owner) && acc(o.pendingOwner)
// @ ensures  acc(o.owner) && acc(o.pendingOwner)
// @ ensures  result == nil ==> old(o.pendingOwner) != "" && callerOf(rlm) == old(o.pendingOwner) && o.owner == old(o.pendingOwner) && o.pendingOwner == ""
// @ ensures  result != nil ==> o.owner == old(o.owner) && o.pendingOwner == old(o.pendingOwner)
func (o *Ownable2Step) AcceptOwnership(_ int, rlm realm) error

// @ requires o != nil && acc(o.owner) && acc(o.pendingOwner)
// @ ensures  acc(o.owner) && acc(o.pendingOwner)
// @ ensures  result == nil ==> callerOf(rlm) == old(o.owner) && o.owner == "" && o.pendingOwner == ""
// @ ensures  result != nil ==> o.owner == old(o.owner) && o.pendingOwner == old(o.pendingOwner)
func (o *Ownable2Step) DropOwnership(_ int, rlm realm) error

// @ requires o != nil && acc(o.owner, 1/4)
// @ ensures  acc(o.owner, 1/4) && result == o.owner
func (o *Ownable2Step) Owner() address

// @ requires o != nil && acc(o.pendingOwner, 1/4)
// @ ensures  acc(o.pendingOwner, 1/4) && result == o.pendingOwner
func (o *Ownable2Step) PendingOwner() address

// @ requires o != nil && acc(o.owner, 1/4)
// @ ensures  acc(o.owner, 1/4) && result == (addr == o.owner)
func (o *Ownable2Step) OwnedBy(addr address) bool

// @ requires o != nil && acc(o.owner, 1/4)
// @ ensures  acc(o.owner, 1/4) && addr == o.owner
func (o *Ownable2Step) AssertOwnedBy(addr address)
