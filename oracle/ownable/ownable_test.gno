package ownable

import (
	"testing"

	"gno.land/p/nt/ownable/v0"
	"gno.land/p/nt/testutils/v0"
)

// Valid, invalid and empty addresses: the clauses must not depend on which.
var addrs = []address{testutils.TestAddress("alice"), testutils.TestAddress("bob"), address("not-an-address"), address("")}

// sample is an Ownable and the shadow owner the model reads as ownerOf.
type sample struct {
	o     *ownable.Ownable
	owner address
}

// reads: Owner and OwnedBy agree with the shadow (nil: no owner at all).
func reads(t *testing.T, s sample, what string) {
	for _, a := range addrs {
		// assume func (o *ownable.Ownable) OwnedBy(addr address) bool
		//   requires o != nil ==> acc(Owned(o), 1/4)
		//   ensures  o != nil ==> acc(Owned(o), 1/4)
		//   ensures  result == (o != nil && addr == ownerOf(o))
		if got := s.o.OwnedBy(a); got != (s.o != nil && a == s.owner) {
			t.Errorf("%s: OwnedBy(%q) = %v, shadow owner %q", what, a, got, s.owner)
		}
	}
	// assume pure func (o *ownable.Ownable) Owner() address
	//   requires o != nil ==> acc(Owned(o), wildcard)
	//   ensures  o == nil ==> result == ""
	//   ensures  o != nil ==> result == ownerOf(o)
	if got := s.o.Owner(); (s.o == nil && got != "") || (s.o != nil && got != s.owner) {
		t.Errorf("%s: Owner() = %q, shadow %q", what, got, s.owner)
	}
}

func TestNewWithAddressOwner(t *testing.T) {
	for _, a := range addrs {
		// assume func ownable.NewWithAddress(addr address) *ownable.Ownable
		//   ensures result != nil && acc(Owned(result)) && ownerOf(result) == addr
		if o := ownable.NewWithAddress(a); o == nil || o.Owner() != a {
			t.Errorf("NewWithAddress(%q) = %v", a, o)
		}
		reads(t, sample{ownable.NewWithAddress(a), a}, "new")
	}
	reads(t, sample{nil, ""}, "nil")
}

// transfer runs TransferOwnership with rlm the current frame (or, stale, the
// test's own, whose Previous panics) and checks the clause against the
// shadow, which it then moves. callerOf is read only on success.
func transfer(t *testing.T, s *sample, rlm realm, newOwner address) error {
	callerOf := func() address { return rlm.Previous().Address() }
	old := s.owner
	// assume func (o *ownable.Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error
	//   requires o != nil ==> acc(Owned(o))
	//   ensures  o != nil ==> acc(Owned(o))
	//   ensures  result == nil ==> o != nil && callerOf(rlm) == old(ownerOf(o)) && ownerOf(o) == newOwner && newOwner.IsValid()
	//   ensures  result != nil && o != nil ==> ownerOf(o) == old(ownerOf(o))
	if err := s.o.TransferOwnership(0, rlm, newOwner); (err == nil && !(s.o != nil && callerOf() == old && s.o.Owner() == newOwner && newOwner.IsValid())) ||
		(err != nil && s.o != nil && s.o.Owner() != old) {
		t.Errorf("TransferOwnership(%q) from %q: err %v, owner now %q", newOwner, old, err, s.o.Owner())
		return err
	} else if err == nil {
		s.owner = newOwner
	}
	return nil
}

// drop runs DropOwnership with rlm the current frame (or, stale, the test's
// own, whose Previous panics) and checks the clause against the shadow,
// which it then clears. callerOf is read only on success.
func drop(t *testing.T, s *sample, rlm realm) error {
	callerOf := func() address { return rlm.Previous().Address() }
	old := s.owner
	// assume func (o *ownable.Ownable) DropOwnership(_ int, rlm realm) error
	//   requires o != nil ==> acc(Owned(o))
	//   ensures  o != nil ==> acc(Owned(o))
	//   ensures  result == nil ==> o != nil && callerOf(rlm) == old(ownerOf(o)) && ownerOf(o) == ""
	//   ensures  result != nil && o != nil ==> ownerOf(o) == old(ownerOf(o))
	if err := s.o.DropOwnership(0, rlm); (err == nil && !(s.o != nil && callerOf() == old && s.o.Owner() == "")) ||
		(err != nil && s.o != nil && s.o.Owner() != old) {
		t.Errorf("DropOwnership() from %q: err %v, owner now %q", old, err, s.o.Owner())
		return err
	} else if err == nil {
		s.owner = ""
	}
	return nil
}

// Every owner (the caller, a stranger, invalid, empty, nil) against every
// new owner, from the current frame and from a stale one; the success path
// must be taken, so the clause is not vacuous.
func TestTransferOwnership(cur realm, t *testing.T) {
	ok := 0
	outer := cur
	func(cur realm) {
		me := cur.Previous().Address()
		owners := append([]address{me}, addrs...)
		for _, start := range owners {
			for _, to := range addrs {
				for _, stale := range []bool{false, true} {
					s := &sample{ownable.NewWithAddress(start), start}
					rlm := cur
					if stale {
						rlm = outer
					}
					if err := s.o.TransferOwnership(0, rlm, to); err == nil {
						ok++
					}
					s = &sample{ownable.NewWithAddress(start), start}
					transfer(t, s, rlm, to)
					reads(t, *s, "after transfer")
				}
			}
			var none sample
			transfer(t, &none, cur, start)
		}
	}(cross(cur))
	if ok == 0 {
		t.Error("no TransferOwnership succeeded")
	}
}

// Every owner (the caller, a stranger, invalid, empty, nil) from the current
// frame and from a stale one; the success path must be taken.
func TestDropOwnership(cur realm, t *testing.T) {
	ok := 0
	outer := cur
	func(cur realm) {
		me := cur.Previous().Address()
		owners := append([]address{me}, addrs...)
		for _, start := range owners {
			for _, stale := range []bool{false, true} {
				s := &sample{ownable.NewWithAddress(start), start}
				rlm := cur
				if stale {
					rlm = outer
				}
				if err := s.o.DropOwnership(0, rlm); err == nil {
					ok++
				}
				s = &sample{ownable.NewWithAddress(start), start}
				drop(t, s, rlm)
				reads(t, *s, "after drop")
			}
		}
		var none sample
		drop(t, &none, cur)
	}(cross(cur))
	if ok == 0 {
		t.Error("no DropOwnership succeeded")
	}
}

func TestAssertOwnedBy(t *testing.T) {
	owner := addrs[0]
	o := ownable.NewWithAddress(owner)
	// assume func (o *ownable.Ownable) AssertOwnedBy(addr address)
	//   requires o != nil ==> acc(Owned(o), 1/4)
	//   ensures  o != nil ==> acc(Owned(o), 1/4)
	//   ensures  o != nil && addr == ownerOf(o)
	if func() bool { o.AssertOwnedBy(owner); return o == nil || owner != o.Owner() }() {
		t.Error("AssertOwnedBy returned with wrong owner")
	}
}
