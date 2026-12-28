package ibh

import "testing"

func TestStaleNextBlock(cur realm, t *testing.T) {
	Touch(cross(cur))
	testing.SkipHeights(1)
	if Fresh() {
		t.Fatal("got true, want false")
	}
}
