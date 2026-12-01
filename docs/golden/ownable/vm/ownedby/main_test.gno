package ownable

import "testing"

// Run against ownable.gno: passes. Run against broken_ownedby.gno: fails here.
func TestOwnedByReportsTheStoredOwner(t *testing.T) {
	a := address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
	if !NewWithAddress(a).OwnedBy(a) {
		t.Errorf("OwnedBy(the stored owner) = false, want true")
	}
}
