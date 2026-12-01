package ownable

// @ use "std/realm"
// @ use "std/address"

import (
	"chain"
	"errors"
)

var (
	ErrUnauthorized   = errors.New("ownable: caller is not owner")
	ErrInvalidAddress = errors.New("ownable: new owner address is invalid")
)

const OwnershipTransferEvent = "OwnershipTransfer"

// Verbatim from gno.land/p/nt/ownable/v0. The property worth proving is
// the one an access-control type exists for: a transfer that fails leaves
// the owner alone, and one that succeeds only does so for the owner.

type Ownable struct {
	owner address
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
// Past a panic nothing has to be proved, so what this states is the path
// that returns: it returns only for the owner.
// @ requires reads(o.owner)
// @ ensures  reads(o.owner) && addr == o.owner
func (o *Ownable) AssertOwnedBy(addr address) {
	if !o.OwnedBy(addr) {
		panic(ErrUnauthorized)
	}
}

// The property an access-control type exists for: a transfer that fails
// leaves the owner alone, and one that succeeds installs exactly the owner
// asked for. What this does NOT say is that the caller was the owner --
// that needs the caller named in the contract, and it is reached here
// through two stubs the model takes on trust.
// @ requires owns(o.owner)
// @ ensures  owns(o.owner)
// @ ensures  result != nil ==> unchanged(o.owner)
// @ ensures  result == nil ==> o.owner == newOwner
// @ ensures  callerOf(rlm) != old(o.owner) ==> unchanged(o.owner)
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
