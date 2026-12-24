package fixedcall

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestLibraryStateByLocal(cur realm, t *testing.T) {
	Set(cross(cur))
}
