package fixedcall

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestLibraryStateByReturn(cur realm, t *testing.T) {
	Set(cross(cur))
}
