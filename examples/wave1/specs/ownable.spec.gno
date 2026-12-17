package ownable

// @ use "std/realm"
// @ use "std/address"

// @ ensures result != nil && owns(*result) && result.owner == addr
func NewWithAddress(addr address) *Ownable

// @ preserves o != nil ==> reads(o.owner, 1/4)
// @ ensures   result == (o != nil && addr == o.owner)
func (o *Ownable) OwnedBy(addr address) bool

// @ preserves o != nil ==> reads(o.owner, 1/4)
// @ ensures   o != nil && addr == o.owner
func (o *Ownable) AssertOwnedBy(addr address)

// Note: TransferOwnership and DropOwnership prove authorization safety and
// unchanged-on-error framing (never liveness that a valid call returns nil),
// because rlm.IsCurrent() is modeled as an uninterpreted havoc stub in
// non-realm p/ packages (speclib/std/realm.spec). A bricked implementation
// that always returns ErrUnauthorized satisfies these safety-only contracts.
// @ preserves o != nil ==> owns(o.owner)
// @ ensures   result == nil ==> o != nil && callerOf(rlm) == old(o.owner) && o.owner == newOwner && newOwner.IsValid()
// @ ensures   result != nil && o != nil ==> unchanged(o.owner)
func (o *Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error

// @ preserves o != nil ==> owns(o.owner)
// @ ensures   result == nil ==> o != nil && callerOf(rlm) == old(o.owner) && o.owner == ""
// @ ensures   result != nil && o != nil ==> unchanged(o.owner)
func (o *Ownable) DropOwnership(_ int, rlm realm) error

// @ preserves o != nil ==> reads(o.owner, 1/4)
// @ ensures   o == nil ==> result == ""
// @ ensures   o != nil ==> result == o.owner
func (o *Ownable) Owner() address
