package foreignobjectinalibraryinnerlist

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestVM(cur realm, t *testing.T) {
	BagSlice(cross(cur))
}
