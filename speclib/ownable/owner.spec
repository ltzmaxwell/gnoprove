// A p/nt/ownable Ownable seen from a client: ownerOf is its owner, read
// through Owned, which whoever may write the owner holds whole. Its field
// is not modelled; oracle/ownable runs every assumed clause below on the VM.

use "std/realm"
use "std/address"

// The Ownable's own state, never looked inside.
predicate Owned(o *ownable.Ownable)

// The owner. Definitional: no body, pinned by the contracts below.
pure func ownerOf(o *ownable.Ownable) address
  requires acc(Owned(o), wildcard)

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about p/nt/ownable. A nil Ownable has no owner.
assume func ownable.NewWithAddress(addr address) *ownable.Ownable
  ensures result != nil && acc(Owned(result)) && ownerOf(result) == addr

assume func (o *ownable.Ownable) OwnedBy(addr address) bool
  requires o != nil ==> acc(Owned(o), 1/4)
  ensures  o != nil ==> acc(Owned(o), 1/4)
  ensures  result == (o != nil && addr == ownerOf(o))

// Owner is a pure read, so a specification may name it (a method could not:
// only a function appears in a pure expression). Assumed, and the oracle
// runs the clauses on the VM.
assume pure func (o *ownable.Ownable) Owner() address
  requires o != nil ==> acc(Owned(o), wildcard)
  ensures  o == nil ==> result == ""
  ensures  o != nil ==> result == ownerOf(o)

// Only the owner, as rlm's caller, moves the owner, and only to a valid address.
assume func (o *ownable.Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error
  requires o != nil ==> acc(Owned(o))
  ensures  o != nil ==> acc(Owned(o))
  ensures  result == nil ==> o != nil && callerOf(rlm) == old(ownerOf(o)) && ownerOf(o) == newOwner && newOwner.IsValid()
  ensures  result != nil && o != nil ==> ownerOf(o) == old(ownerOf(o))

// Only the owner drops ownership: the owner becomes empty.
assume func (o *ownable.Ownable) DropOwnership(_ int, rlm realm) error
  requires o != nil ==> acc(Owned(o))
  ensures  o != nil ==> acc(Owned(o))
  ensures  result == nil ==> o != nil && callerOf(rlm) == old(ownerOf(o)) && ownerOf(o) == ""
  ensures  result != nil && o != nil ==> ownerOf(o) == old(ownerOf(o))
