package ownable

import "testing"

var owner = address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")

// Run against ownable.gno: passes. Against broken_always_panics.gno: panics here.
func TestTheOwnerIsLetThrough(t *testing.T) {
	NewWithAddress(owner).AssertOwnedBy(owner)
}

// Just outside AssertOwnedBy's nopanic condition: a stranger, and a nil receiver.
func TestAStrangerIsStopped(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("AssertOwnedBy(a stranger) returned; want a panic")
		}
	}()
	NewWithAddress(owner).AssertOwnedBy(address("g1us8428u2a5satrlxzagqqa5m6vmuze025anjlj"))
}

func TestNilIsStopped(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("nil AssertOwnedBy returned; want a panic")
		}
	}()
	var o *Ownable
	o.AssertOwnedBy(owner)
}

// Inside the condition with the empty address as owner: returns on ownable.gno,
// panics on broken_assert_panics.gno.
func TestTheEmptyOwnerIsLetThrough(t *testing.T) {
	NewWithAddress(address("")).AssertOwnedBy(address(""))
}
