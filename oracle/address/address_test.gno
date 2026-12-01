package address

import "testing"

// Valid, invalid and empty: the clause does not depend on IsValid.
var samples = []address{
	"g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5",
	"g1manfred47kzduec920z88wfr64ylksmdcedlf5",
	"not-an-address",
	"",
}

// TestClausesHoldOnTheMachine restates `speclib/std/address.spec`.
func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, a := range samples {
		// assume pure func (a address) String() string
		//   ensures result == a
		if a.String() != string(a) {
			t.Errorf("String() of %q is %q", string(a), a.String())
		}
		// assume pure func (a address) IsValid() bool
		if a.IsValid() != a.IsValid() {
			t.Errorf("IsValid() of %q is not a function of the address", string(a))
		}
	}
}
