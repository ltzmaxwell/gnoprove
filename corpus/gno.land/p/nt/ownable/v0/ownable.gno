package ownable

// @ use "std/realm"
// @ use "std/address"

import (
	"chain"
	"errors"
)

// Verbatim from gno.land/p/nt/ownable/v0 (ownable.gno, errors.gno) but for
// `// @` lines: the whole package. Proved: only the owner transfers or drops
// ownership; a call by anyone else returns an error and leaves the owner.

var (
	ErrUnauthorized   = errors.New("ownable: caller is not owner")
	ErrInvalidAddress = errors.New("ownable: new owner address is invalid")
)

const OwnershipTransferEvent = "OwnershipTransfer"

type Ownable struct {
	owner address
}

// @ ensures result != nil && owns(result.owner) && result.owner == addr
func NewWithAddress(addr address) *Ownable {
	return &Ownable{
		owner: addr,
	}
}

// OwnedBy reports whether addr is the current owner.
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && result == (addr == o.owner)
func (o *Ownable) OwnedBy(addr address) bool {
	if o == nil {
		return false
	}
	return addr == o.owner
}

// AssertOwnedBy panics with ErrUnauthorized if addr is not the owner.
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && addr == o.owner
func (o *Ownable) AssertOwnedBy(addr address) {
	if !o.OwnedBy(addr) {
		panic(ErrUnauthorized)
	}
}

// Only the owner transfers: a caller that is not the owner gets an error
// and the owner stays; a success installs exactly the owner asked for.
// @ requires owns(o.owner)
// @ ensures  owns(o.owner)
// @ ensures  callerOf(rlm) != old(o.owner) ==> result != nil && unchanged(o.owner)
// @ ensures  result != nil ==> unchanged(o.owner)
// @ ensures  result == nil ==> callerOf(rlm) == old(o.owner) && o.owner == newOwner && newOwner.IsValid()
func (o *Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error {
	if !rlm.IsCurrent() {
		return ErrUnauthorized
	}
	caller := rlm.Previous().Address()
	if !o.OwnedBy(caller) {
		return ErrUnauthorized
	}
	if !newOwner.IsValid() {
		return ErrInvalidAddress
	}
	prevOwner := o.owner
	o.owner = newOwner
	chain.Emit(
		OwnershipTransferEvent,
		"from", prevOwner.String(),
		"to", newOwner.String(),
	)
	return nil
}

// Only the owner drops ownership, and a drop leaves no owner.
// @ requires owns(o.owner)
// @ ensures  owns(o.owner)
// @ ensures  callerOf(rlm) != old(o.owner) ==> result != nil && unchanged(o.owner)
// @ ensures  result != nil ==> unchanged(o.owner)
// @ ensures  result == nil ==> callerOf(rlm) == old(o.owner) && o.owner == ""
func (o *Ownable) DropOwnership(_ int, rlm realm) error {
	if !rlm.IsCurrent() {
		return ErrUnauthorized
	}
	caller := rlm.Previous().Address()
	if !o.OwnedBy(caller) {
		return ErrUnauthorized
	}
	prevOwner := o.owner
	o.owner = ""
	chain.Emit(
		OwnershipTransferEvent,
		"from", prevOwner.String(),
		"to", "",
	)
	return nil
}

// Owner returns the owner address.
// @ requires o != nil ==> reads(o.owner)
// @ ensures  o != nil ==> reads(o.owner) && result == o.owner
// @ ensures  o == nil ==> result == ""
func (o *Ownable) Owner() address {
	if o == nil {
		return address("")
	}
	return o.owner
}
