package ownable

import "testing"

var stranger = address("g1manfred47kzduec920z88wfr64ylksmdcedlf5")

// Run against ownable.gno: passes. Against broken_nil_owner.gno: fails here.
func TestNilOwnableReportsNobody(t *testing.T) {
	var o *Ownable
	if got := o.Owner(); got != address("") {
		t.Errorf("nil Owner() = %q, want the empty address", got)
	}
	if o.OwnedBy(stranger) {
		t.Errorf("nil OwnedBy(a stranger) = true: a stranger is reported as owner of a nil Ownable")
	}
}
