package ownable

import "testing"

// Run against ownable.gno: passes. Run against broken_constructor.gno: fails here.
func TestConstructorStoresTheArgument(t *testing.T) {
	a := address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
	if got := NewWithAddress(a).Owner(); got != a {
		t.Errorf("Owner() = %q, want the constructor's argument %q", got, a)
	}
}
