package ownable2step

// @ use "std/realm"
// @ use "std/address"

import (
	"chain"
	"errors"
)

// Verbatim from gno.land/p/nt/ownable2step/v0 (ownable.gno, errors.gno) but
// for `// @` lines: the whole package. Proved: only the owner names a pending
// owner or drops ownership; only the pending owner completes a transfer, and
// completing it clears the pending slot, which holds a valid address or "".

var (
	ErrNoPendingOwner      = errors.New("ownable2step: no pending owner")
	ErrUnauthorized        = errors.New("ownable2step: caller is not owner")
	ErrPendingUnauthorized = errors.New("ownable2step: caller is not pending owner")
	ErrInvalidAddress      = errors.New("ownable2step: new owner address is invalid")
)

const OwnershipTransferEvent = "OwnershipTransfer"

// @ invariant Ownable2Step(o): o.pendingOwner == "" || o.pendingOwner.IsValid()
type Ownable2Step struct {
	owner        address
	pendingOwner address
}

// @ ensures result != nil && owns(result.owner)
// @ ensures result.owner == addr && result.pendingOwner == ""
func NewWithAddress(addr address) *Ownable2Step {
	return &Ownable2Step{
		owner:        addr,
		pendingOwner: "",
	}
}

// The owner never changes here; only the owner names a pending owner.
// @ requires owns(o.owner) && owns(o.pendingOwner)
// @ ensures  owns(o.owner) && owns(o.pendingOwner) && unchanged(o.owner)
// @ ensures  callerOf(rlm) != o.owner ==> result != nil && unchanged(o.pendingOwner)
// @ ensures  result != nil ==> unchanged(o.pendingOwner)
// @ ensures  result == nil ==> callerOf(rlm) == o.owner && o.pendingOwner == newOwner
func (o *Ownable2Step) TransferOwnership(_ int, rlm realm, newOwner address) error {
	if !rlm.IsCurrent() {
		return ErrUnauthorized
	}
	if rlm.Previous().Address() != o.owner {
		return ErrUnauthorized
	}
	if !newOwner.IsValid() {
		return ErrInvalidAddress
	}
	o.pendingOwner = newOwner
	return nil
}

// Only the pending owner completes the transfer, which clears the slot.
// @ requires owns(o.owner) && owns(o.pendingOwner)
// @ ensures  owns(o.owner) && owns(o.pendingOwner)
// @ ensures  callerOf(rlm) != old(o.pendingOwner) ==> result != nil && unchanged(o.owner, o.pendingOwner)
// @ ensures  result != nil ==> unchanged(o.owner, o.pendingOwner)
// @ ensures  result == nil ==> callerOf(rlm) == old(o.pendingOwner) && old(o.pendingOwner) != ""
// @ ensures  result == nil ==> o.owner == old(o.pendingOwner) && o.pendingOwner == ""
func (o *Ownable2Step) AcceptOwnership(_ int, rlm realm) error {
	if o.pendingOwner.String() == "" {
		return ErrNoPendingOwner
	}
	if !rlm.IsCurrent() {
		return ErrPendingUnauthorized
	}
	if rlm.Previous().Address() != o.pendingOwner {
		return ErrPendingUnauthorized
	}
	o.owner = o.pendingOwner
	o.pendingOwner = ""
	return nil
}

// Only the owner drops ownership; a drop clears the owner and the pending slot.
// @ requires owns(o.owner) && owns(o.pendingOwner)
// @ ensures  owns(o.owner) && owns(o.pendingOwner)
// @ ensures  callerOf(rlm) != old(o.owner) ==> result != nil && unchanged(o.owner, o.pendingOwner)
// @ ensures  result != nil ==> unchanged(o.owner, o.pendingOwner)
// @ ensures  result == nil ==> callerOf(rlm) == old(o.owner) && o.owner == "" && o.pendingOwner == ""
func (o *Ownable2Step) DropOwnership(_ int, rlm realm) error {
	if !rlm.IsCurrent() {
		return ErrUnauthorized
	}
	if rlm.Previous().Address() != o.owner {
		return ErrUnauthorized
	}
	prevOwner := o.owner
	o.owner = ""
	o.pendingOwner = ""
	chain.Emit(
		OwnershipTransferEvent,
		"from", prevOwner.String(),
		"to", "",
	)
	return nil
}

// Owner returns the current owner address.
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && result == o.owner
func (o *Ownable2Step) Owner() address {
	return o.owner
}

// PendingOwner returns the pending owner address (empty if none).
// @ requires reads(o.pendingOwner)
// @ ensures  reads(o.pendingOwner) && result == o.pendingOwner
func (o *Ownable2Step) PendingOwner() address {
	return o.pendingOwner
}

// OwnedBy reports whether the given address is the current owner.
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && result == (addr == o.owner)
func (o *Ownable2Step) OwnedBy(addr address) bool {
	return addr == o.owner
}

// AssertOwnedBy panics with ErrUnauthorized if addr is not the owner.
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && addr == o.owner
func (o *Ownable2Step) AssertOwnedBy(addr address) {
	if addr != o.owner {
		panic(ErrUnauthorized)
	}
}
