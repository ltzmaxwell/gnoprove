package ecaasr166

import "testing"

func TestEntryCalledAsASubRealm(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != "gno.land/r/ecaasr166#x" {
		t.Fatal("got", got, "want", "gno.land/r/ecaasr166#x")
	}
}
