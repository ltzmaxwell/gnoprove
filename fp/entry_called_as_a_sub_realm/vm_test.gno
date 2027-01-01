package ecaasr166

import "testing"

// PANICS: cannot reassign the crossing `cur` parameter
// The gno it was found on ran it and answered as wanted here.
func TestEntryCalledAsASubRealm(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != "gno.land/r/ecaasr166#x" {
		t.Fatal("got", got, "want", "gno.land/r/ecaasr166#x")
	}
}
