package ownable

import "testing"

var (
	alice = address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
	bob   = address("g1manfred47kzduec920z88wfr64ylksmdcedlf5")
)

// One test per claim on the page: each would fail if its claim were false.
func TestNewWithAddressStoresTheArgument(t *testing.T) {
	if got := NewWithAddress(alice).owner; got != alice {
		t.Errorf("stored %q, want %q", got, alice)
	}
	if got := NewWithAddress(address("")).owner; got != "" {
		t.Errorf("stored %q, want the empty address", got)
	}
}

func TestOwnerReportsIt(t *testing.T) {
	if got := NewWithAddress(alice).Owner(); got != alice {
		t.Errorf("Owner() = %q, want %q", got, alice)
	}
}

func TestOwnedByReportsIt(t *testing.T) {
	o := NewWithAddress(alice)
	if !o.OwnedBy(alice) {
		t.Errorf("OwnedBy(the owner) is false")
	}
	if o.OwnedBy(bob) {
		t.Errorf("OwnedBy(a stranger) is true")
	}
	e := NewWithAddress(address(""))
	if !e.OwnedBy(address("")) {
		t.Errorf("OwnedBy(empty) is false on an Ownable whose owner is the empty address")
	}
}

func TestNilOwnableReportsNobody(t *testing.T) {
	var o *Ownable
	if got := o.Owner(); got != address("") {
		t.Errorf("nil Owner() = %q, want the empty address", got)
	}
	if o.OwnedBy(alice) {
		t.Errorf("nil OwnedBy(a stranger) = true")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("nil AssertOwnedBy did not panic")
			}
		}()
		o.AssertOwnedBy(alice)
	}()
}

func TestAssertOwnedByReportsIt(t *testing.T) {
	NewWithAddress(alice).AssertOwnedBy(alice) // returns only for the owner
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("AssertOwnedBy(a stranger) did not panic")
			}
		}()
		NewWithAddress(alice).AssertOwnedBy(bob)
	}()
}

// AssertOwnedBy's boundary: returns for the owner and panics for a stranger or
// a nil receiver. The page makes no nopanic claim for it (see Not proved here).
func TestAssertOwnedByBoundary(t *testing.T) {
	NewWithAddress(alice).AssertOwnedBy(alice) // inside: returns
	for _, tc := range []struct {
		name string
		call func()
	}{
		{"stranger", func() { NewWithAddress(alice).AssertOwnedBy(bob) }},
		{"nil receiver", func() { var o *Ownable; o.AssertOwnedBy(alice) }},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("AssertOwnedBy(%s) did not panic", tc.name)
				}
			}()
			tc.call()
		}()
	}
}
