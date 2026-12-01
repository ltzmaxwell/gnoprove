package ownable

// Excerpt of gno.land/p/nt/ownable/v0: the constructor and the three read
// functions these claims need. TransferOwnership and DropOwnership are cut;
// the README says what that leaves unproved.

import "errors"

var ErrUnauthorized = errors.New("ownable: caller is not owner")

type Ownable struct {
	owner address
}

// NewWithAddress creates an Ownable with the given address as owner.
// @ nopanic
// @ ensures result != nil && owns(result.owner) && result.owner == addr
func NewWithAddress(addr address) *Ownable {
	return &Ownable{
		owner: addr,
	}
}

// OwnedBy reports whether addr is the current owner; a nil receiver owns
// nothing, so it reports false.
// @ nopanic
// @ requires o != nil ==> reads(o.owner)
// @ ensures  o != nil ==> reads(o.owner) && result == (addr == o.owner)
// @ ensures  o != nil ==> o.owner == old(o.owner)
// @ ensures  o == nil ==> result == false
func (o *Ownable) OwnedBy(addr address) bool {
	if o == nil {
		return false
	}
	return addr == o.owner
}

// AssertOwnedBy panics with ErrUnauthorized if addr is not the owner; a nil
// receiver owns nothing, so it panics there too and never returns.
// @ nopanic if o != nil && addr == o.owner
// @ requires o != nil ==> reads(o.owner)
// @ ensures  o != nil ==> reads(o.owner) && addr == o.owner
// @ ensures  o == nil ==> false
func (o *Ownable) AssertOwnedBy(addr address) {
	if addr == address("") {
		panic(ErrUnauthorized)
	}
	if !o.OwnedBy(addr) {
		panic(ErrUnauthorized)
	}
}

// Owner returns the owner address.
// @ nopanic
// @ requires o != nil ==> reads(o.owner)
// @ ensures  o != nil ==> reads(o.owner) && result == o.owner
// @ ensures  o == nil ==> result == ""
func (o *Ownable) Owner() address {
	if o == nil {
		return address("")
	}
	return o.owner
}
